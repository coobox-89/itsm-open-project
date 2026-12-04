// The ITIL processes of each ticket type, in the ITIL base and swarming
// models: the opening forms, the ITIL record, triage, Yes/No conditions,
// approvals and the visual process designer that reshapes the forms.
const { test, expect } = require("@playwright/test");
const { signIn, open, api, walk, watchErrors, noHorizontalScroll } = require("./helpers");

async function setMode(page, mode) {
  const s = (await api(page, "GET", "/admin/settings")).body;
  expect((await api(page, "PUT", "/admin/settings", { ...s, workflow: mode })).status).toBe(200);
}

const current = (page) => page.locator("[aria-current=step]");
const steps = (page) => page.getByLabel("Prossimi passi");
const record = (page, label) => page.getByLabel(`Scheda ${label}`);

test("processi ITIL e Swarming", async ({ page }) => {
  const errors = watchErrors(page, /422/);
  await signIn(page, "admin");
  await setMode(page, "itil");
  let inc;

  await test.step("il form di apertura dell'incident chiede i campi ITIL e calcola la priorità", async () => {
    await open(page, "/nuovo");
    const card = page.getByLabel("Scheda Incident");
    await expect(card).toContainText("Registrazione");
    await expect(card).toContainText("ITIL base");
    await page.getByPlaceholder("Es. La VPN non si connette").fill("Processo: server di stampa giù");
    await page.locator("label", { hasText: "Categoria" }).locator("select").selectOption("Stampanti");
    await card.getByLabel("Canale di ingresso").selectOption("phone");
    await card.getByLabel("Impatto").selectOption("2");
    await card.getByLabel("Urgenza").selectOption("1");
    await expect(page.getByTestId("computed-priority")).toContainText("P2");
    await page.getByRole("button", { name: "Crea ticket" }).click();
    await expect(page.locator("main h1")).toContainText("server di stampa");
    inc = (await api(page, "GET", "/tickets/" + page.url().split("/ticket/")[1])).body;
    expect(inc.priority).toBe(2);
    expect(inc.fields).toMatchObject({ channel: "phone", impact: "2", urgency: "1" });
    await expect(current(page)).toHaveText("Registrazione");
  });

  await test.step("triage: presa in carico, priorità, categoria e gruppo prima di proseguire", async () => {
    await steps(page).getByRole("button", { name: "Triage" }).click();
    await expect(current(page)).toHaveText("Triage");
    const checks = page.getByLabel("Controlli del triage");
    await expect(page.getByText("Per completare la fase servono")).toBeVisible();
    await checks.getByRole("button", { name: /Prendi in carico/ }).click();
    await expect(page.getByLabel("Assegnato a")).toHaveValue("Giulia Ferri");
    await record(page, "Incident").getByLabel("Gruppo di supporto").selectOption("Service Desk");
    await page.getByRole("button", { name: /Salva scheda \(1\)/ }).click();
    await expect(page.getByText("Per completare la fase servono")).toHaveCount(0);

    // È una service request? No, then the automatic major incident check, then diagnosis.
    const sr = steps(page).getByRole("group", { name: "È una service request?" });
    await sr.getByRole("button", { name: "No" }).click();
    await expect(sr).toContainText("È un major incident? No");
    await sr.getByRole("button", { name: "Diagnosi", exact: true }).click();
    await expect(current(page)).toHaveText("Diagnosi");
  });

  await test.step("escalation funzionale: Sì chiede il motivo prima di passare al 2° livello", async () => {
    await record(page, "Incident").getByLabel("Sintomi e diagnosi").fill("Lo spooler non risponde, riavvio senza effetto");
    await page.getByRole("button", { name: /Salva scheda \(1\)/ }).click();
    const esc = steps(page).getByRole("group", { name: "Serve un'escalation funzionale?" });
    await esc.getByRole("button", { name: "Sì" }).click();
    await esc.getByRole("button", { name: "Escalation 2° / 3° livello" }).click();
    const entry = page.getByRole("dialog", { name: "Per passare a Escalation 2° / 3° livello" });
    await entry.getByLabel("Motivo dell'escalation").fill("Serve il fornitore della stampante");
    await entry.getByRole("button", { name: /Conferma e passa/ }).click();
    await expect(current(page)).toHaveText("Escalation 2° / 3° livello");
    const t = (await api(page, "GET", "/tickets/" + inc.id)).body;
    expect(t.fields.escalationReason).toBe("Serve il fornitore della stampante");
  });

  await test.step("il server rifiuta i passaggi non previsti dal processo", async () => {
    const r = await api(page, "PATCH", "/tickets/" + inc.id, { stage: "closed" });
    expect(r.status).toBe(422);
    expect(r.body.error).toContain("non consente");
  });

  await test.step("change: RFC, valutazione, approvazione del CAB e pianificazione", async () => {
    await open(page, "/nuovo");
    await page.getByRole("button", { name: /Change/ }).click();
    const card = page.getByLabel("Scheda Change");
    await expect(card).toContainText("Richiesta di change (RFC)");
    await page.getByPlaceholder("Es. La VPN non si connette").fill("Processo: aggiornamento switch");
    await card.getByLabel("Tipo di change").selectOption("normal");
    await card.getByLabel("Motivazione").fill("Firmware vulnerabile");
    await page.getByRole("button", { name: "Crea ticket" }).click();
    await expect(page.getByText(/^CHG-\d+$/)).toBeVisible();
    await expect(current(page)).toHaveText("Richiesta di change (RFC)");
    const chg = (await api(page, "GET", "/tickets/" + page.url().split("/ticket/")[1])).body;

    await steps(page).getByRole("button", { name: "Valutazione" }).click();
    await expect(current(page)).toHaveText("Valutazione");
    const rec = record(page, "Change");
    await rec.getByLabel("Rischio").selectOption("medium");
    await rec.getByLabel("Piano di implementazione").fill("Aggiornamento a caldo, uno switch alla volta");
    await rec.getByLabel("Piano di rollback").fill("Firmware precedente dalla partizione di backup");
    await page.getByRole("button", { name: /Salva scheda \(3\)/ }).click();
    await steps(page).getByRole("button", { name: "Chiedi: Approvazione del CAB" }).click();
    await expect(current(page)).toHaveText(/Approvazione del CAB/);

    const list = (await api(page, "GET", "/approvals")).body.items;
    const a = list.find((x) => x.ticketId === chg.id && x.status === "pending");
    expect(a).toBeTruthy();
    expect((await api(page, "POST", `/approvals/${a.id}/decision`, { approve: true, comment: "Ok dal CAB" })).status).toBe(200);
    await page.reload();
    await expect(current(page)).toHaveText("Pianificato");
  });

  await test.step("la console admin passa al modello Swarming", async () => {
    await open(page, "/admin/workflow");
    await page.getByRole("radio", { name: /Swarming/ }).click();
    await expect(page.getByRole("link", { name: "Disegna il processo Incident" })).toContainText("Nello sciame");
    await page.getByRole("button", { name: "Salva modifiche" }).click();
    await expect.poll(async () => (await api(page, "GET", "/workflows")).body.mode).toBe("swarming");
  });

  await test.step("Swarming: il form e la scheda cambiano, lo sciame sostituisce i livelli", async () => {
    await open(page, "/nuovo");
    await expect(page.getByLabel("Scheda Incident")).toContainText("Swarming");

    await open(page, "/ticket/" + inc.id);
    await expect(page.getByLabel("Fasi del workflow").getByText("Escalation 2° / 3° livello")).toHaveCount(0);
    await expect(page.getByLabel("Fasi del workflow").getByText("Nello sciame")).toBeVisible();

    const inc2 = (await api(page, "POST", "/tickets", { type: "incident", title: "Processo: VPN lenta", category: "Rete e VPN", fields: { impact: "2", urgency: "2" } })).body;
    await walk(page, inc2.id, [{ stage: "triage" }, { take: true }]);
    await open(page, "/ticket/" + inc2.id);
    await expect(current(page)).toHaveText("Triage");
    await record(page, "Incident").getByLabel("Tipo di sciame").selectOption("dispatch");
    await page.getByRole("button", { name: /Salva scheda \(1\)/ }).click();
    const sr = steps(page).getByRole("group", { name: "È una service request?" });
    await sr.getByRole("button", { name: "No" }).click();
    await sr.getByRole("button", { name: "Nello sciame" }).click();
    await expect(current(page)).toHaveText("Nello sciame");

    const members = page.getByLabel("Membri dello sciame").locator("li[data-member]");
    await expect(members).toHaveCount(1);
    await page.getByLabel("Coinvolgi un esperto").selectOption({ index: 1 });
    await expect(members).toHaveCount(2);
    await expect(page.getByText("Owner", { exact: true })).toBeVisible();
  });

  await test.step("service request: l'elemento del catalogo decide l'approvazione", async () => {
    await open(page, "/nuovo");
    await page.getByRole("button", { name: /Service request/ }).click();
    const card = page.getByLabel("Scheda Service request");
    await card.getByLabel("Elemento del catalogo").selectOption("password");
    await expect(card).toContainText("non richiede approvazione");
    await card.getByLabel("Elemento del catalogo").selectOption("software");
    await expect(card).toContainText("va al responsabile per l'approvazione");
  });

  await test.step("il menu mostra i ticket aperti per tipo e apre la lista filtrata", async () => {
    await open(page, "/");
    const menu = page.getByLabel("Ticket aperti per tipo");
    const open_ = (await api(page, "GET", "/tickets?view=open&limit=1")).body.openByType;
    for (const [label, type] of [["Incident", "incident"], ["Problem", "problem"], ["Change", "change"], ["Service request", "request"]]) {
      await expect(menu.getByRole("link", { name: new RegExp("^" + label) })).toContainText(String(open_[type]));
    }
    await menu.getByRole("link", { name: /^Change/ }).click();
    await expect(page.getByLabel("Tipo di ticket")).toHaveValue("change");
  });

  await test.step("mobile", async () => {
    await page.setViewportSize({ width: 390, height: 844 });
    await open(page, "/ticket/" + inc.id);
    await expect(current(page)).toBeVisible();
    await noHorizontalScroll(page);
    await page.setViewportSize({ width: 1440, height: 900 });
  });

  await setMode(page, "itil");
  errors.check();
});

test("designer dei processi: i blocchi cambiano i form", async ({ page }) => {
  const errors = watchErrors(page, /422/);
  await signIn(page, "admin");
  await setMode(page, "itil");

  await test.step("il processo Incident predefinito segue il flusso ITIL", async () => {
    await open(page, "/admin/workflow");
    await page.getByRole("link", { name: "Disegna il processo Incident" }).click();
    await expect(page.getByRole("heading", { name: "Processo Incident" })).toBeVisible();
    for (const s of ["Registrazione", "Triage", "Diagnosi", "Risoluzione", "Chiusura"])
      await expect(page.getByTestId("pnode-stage").filter({ has: page.getByText(s, { exact: true }) }).first()).toBeVisible();
    await expect(page.getByTestId("pnode-decision").filter({ hasText: "È una service request?" })).toBeVisible();
    await expect(page.getByTestId("pnode-decision").filter({ hasText: "È un major incident?" })).toBeVisible();
    await expect(page.getByLabel("Form di apertura")).toContainText("Impatto");
    await expect(page.getByLabel("Form di apertura")).not.toContainText("Utenti coinvolti");
  });

  await test.step("un blocco trascinato ma non collegato non si salva", async () => {
    await page.getByRole("button", { name: "Email", exact: true }).dragTo(page.getByLabel("Tela del processo"), { targetPosition: { x: 120, y: 120 } });
    await expect(page.getByTestId("pnode-email")).toHaveCount(1);
    await page.getByRole("button", { name: "Salva processo" }).click();
    await expect(page.getByRole("alert")).toContainText("collega l'azione al blocco successivo");
    await page.getByTestId("pnode-email").click();
    await page.keyboard.press("Delete");
    await expect(page.getByTestId("pnode-email")).toHaveCount(0);
  });

  await test.step("un campo in più nella fase di registrazione compare nel form di apertura", async () => {
    await page.getByTestId("pnode-stage").filter({ has: page.getByText("Registrazione", { exact: true }) }).click();
    await page.getByLabel("Utenti coinvolti: mostra").check();
    await page.getByLabel("Recapito del richiedente: per completare").check();
    await page.getByRole("button", { name: "Salva processo" }).click();
    await expect(page.getByText("Processo salvato")).toBeVisible();
    await expect(page.getByText("personalizzato")).toBeVisible();

    await open(page, "/nuovo");
    const card = page.getByLabel("Scheda Incident");
    await expect(card.getByLabel("Utenti coinvolti")).toBeVisible();
    await expect(card.locator("label", { hasText: "Recapito del richiedente" })).toContainText("*");
  });

  await test.step("il ripristino torna al processo ITIL predefinito", async () => {
    await open(page, "/admin/workflow/processo/incident/itil");
    await page.getByRole("button", { name: "Ripristina predefinito" }).click();
    await page.getByRole("button", { name: "Conferma ripristino" }).click();
    await expect(page.getByText("predefinito ITIL")).toBeVisible();
    await open(page, "/nuovo");
    await expect(page.getByLabel("Scheda Incident")).toBeVisible();
    await expect(page.getByLabel("Scheda Incident").getByLabel("Utenti coinvolti")).toHaveCount(0);
  });

  errors.check();
});
