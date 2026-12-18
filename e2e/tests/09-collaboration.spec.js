// Working together on a ticket: two agents see each other, mentions and
// followers get a notification, checklists come from templates.
const { test, expect } = require("@playwright/test");
const { signIn, open, api, watchErrors } = require("./helpers");

const tag = Date.now().toString(36);

test("menzioni, segui, chi sta scrivendo e checklist", async ({ page, browser }) => {
  const errors = watchErrors(page, /40[134]|422/);
  await signIn(page, "admin");
  // Automatic templates of earlier runs would add their steps too.
  for (const c of (await api(page, "GET", "/checklist-templates")).body.items.filter((c) => c.name.startsWith("Nuovo assunto ")))
    await api(page, "DELETE", `/admin/checklist-templates/${c.id}`);

  await test.step("un modello di checklist automatico per le service request", async () => {
    await open(page, "/admin/risposte");
    await page.getByRole("button", { name: "Nuovo modello" }).click();
    await page.locator("label", { hasText: /^Nome/ }).locator("input").fill(`Nuovo assunto ${tag}`);
    await page.locator("label", { hasText: "Tipo di ticket" }).locator("select").selectOption("request");
    await page.locator("label", { hasText: /^Punti/ }).locator("textarea").fill("Crea l'account\nPrepara il portatile\nConsegna il badge");
    await page.getByRole("switch").last().click();
    await page.getByRole("button", { name: "Salva" }).click();
    await expect(page.locator("li", { hasText: `Nuovo assunto ${tag}` })).toContainText("3 punti · Service request · automatico");
  });

  const t = (await api(page, "POST", "/tickets", { type: "request", title: `Arriva Paolo ${tag}`, description: "Lunedì", requester: "Anna Rossi" })).body;

  await test.step("la checklist parte dal modello e si spunta", async () => {
    await open(page, `/ticket/${t.id}`);
    const list = page.getByRole("list", { name: "Checklist" });
    await expect(list.locator("li")).toHaveCount(3);
    await page.getByRole("checkbox", { name: "Crea l'account" }).check();
    await expect(page.getByLabel("Punti fatti")).toHaveText("1/3");
    await page.getByLabel("Nuovo punto della checklist").fill("Aggiungi alla mailing list");
    await page.getByRole("button", { name: "Aggiungi il punto" }).click();
    await expect(page.getByLabel("Punti fatti")).toHaveText("1/4");
    await page.reload();
    await expect(page.getByRole("checkbox", { name: "Crea l'account" })).toBeChecked();
  });

  const agentContext = await browser.newContext();
  const agent = await agentContext.newPage();
  await signIn(agent, "agent");

  await test.step("due agenti sullo stesso ticket si vedono", async () => {
    await open(agent, `/ticket/${t.id}`);
    await expect(agent.getByRole("status").filter({ hasText: "Giulia Ferri" })).toContainText("sta guardando");
    await page.getByLabel("Risposta", { exact: true }).fill("Buongiorno Anna, ");
    await expect(agent.getByRole("status").filter({ hasText: "Giulia Ferri" })).toContainText("sta scrivendo", { timeout: 20_000 });
    await page.getByLabel("Risposta", { exact: true }).fill("");
  });

  await test.step("una menzione avvisa il collega, che poi segue il ticket", async () => {
    await page.getByRole("button", { name: "Nota interna" }).click();
    await page.getByLabel("Nota interna").fill("@Luc");
    await page.getByRole("listbox", { name: "Persone da menzionare" }).getByRole("option", { name: /Luca Bassi/ }).click();
    await expect(page.getByLabel("Nota interna")).toHaveValue("@Luca Bassi ");
    await page.getByLabel("Nota interna").pressSequentially("prepari tu il portatile?");
    await page.getByRole("button", { name: "Salva nota" }).click();
    await expect(page.getByText("Nota interna salvata")).toBeVisible();

    await agent.reload();
    await agent.getByRole("button", { name: /Notifiche, \d+ da leggere/ }).click();
    await expect(agent.getByRole("dialog", { name: "Notifiche" })).toContainText(`Giulia Ferri ti ha menzionato su ${t.key}`);
    await agent.keyboard.press("Escape");
    await open(agent, `/ticket/${t.id}`);
    await expect(agent.getByRole("button", { name: "Smetti di seguire" })).toBeVisible();
  });

  await test.step("chi segue riceve le novità, chi scrive no", async () => {
    await page.getByRole("button", { name: /^Segui/ }).click();
    await expect(page.getByText("Segui il ticket")).toBeVisible();
    const before = (await api(page, "GET", "/notifications")).body.items.length;
    await agent.getByRole("button", { name: "Nota interna" }).click();
    await agent.getByLabel("Nota interna").fill("Portatile pronto");
    await agent.getByRole("button", { name: "Salva nota" }).click();
    await expect(agent.getByText("Nota interna salvata")).toBeVisible();
    await expect.poll(async () => (await api(page, "GET", "/notifications")).body.items.map((n) => n.title)).toContain(`Luca Bassi ha lasciato una nota su ${t.key}`);
    const agentNotes = (await api(agent, "GET", "/notifications")).body.items.filter((n) => n.title.includes("ha lasciato una nota"));
    expect(agentNotes).toHaveLength(0);
    expect((await api(page, "GET", "/notifications")).body.items.length).toBe(before + 1);
  });

  await test.step("il richiedente non vede checklist né chi segue", async () => {
    const req = await browser.newContext();
    const rp = await req.newPage();
    await signIn(rp, "requester");
    const own = (await api(rp, "GET", `/tickets/${t.id}`)).body;
    expect(own.checklist).toBeUndefined();
    expect(own.followers).toBeUndefined();
    expect((await api(rp, "POST", `/tickets/${t.id}/presence`, { editing: false })).status).toBe(403);
    await req.close();
  });

  await agentContext.close();
  for (const c of (await api(page, "GET", "/checklist-templates")).body.items.filter((c) => c.name === `Nuovo assunto ${tag}`))
    await api(page, "DELETE", `/admin/checklist-templates/${c.id}`);
  errors.check();
});
