// Approvals and custom automations: the service request process asks the
// manager for catalog items that need approval, from the app and from the
// email link; the visual editor of extra automations; notifications and the outbox.
const { test, expect } = require("@playwright/test");
const { signIn, open, api, watchErrors, noHorizontalScroll } = require("./helpers");

const tag = Date.now().toString(36);

test("approvazione del manager da app e da email, automazioni aggiuntive", async ({ page, browser }) => {
  const errors = watchErrors(page, /409|422/);
  await signIn(page, "admin");

  await test.step("l'automazione di esempio è pronta come bozza: l'approvazione la fa il processo", async () => {
    await open(page, "/admin/workflow");
    const card = page.locator("main a", { hasText: "Richiesta asset aziendale" });
    await expect(card).toContainText("Bozza");
    await card.click();
    await expect(page.getByTestId("node-approval")).toContainText("Giulia Ferri");
    await expect(page.locator(".react-flow__edge")).toHaveCount(6);
    await expect(page.getByRole("switch", { name: "Attivo" })).toHaveAttribute("aria-checked", "false");
  });

  let first;
  await test.step("la richiesta di un PC aspetta il manager, che la approva dall'app", async () => {
    const r = await api(page, "POST", "/tickets", {
      type: "request",
      title: `Portatile per nuova assunzione ${tag}`,
      description: "Serve entro lunedì",
      requester: "Anna Rossi",
      category: "Postazioni di lavoro",
      fields: { catalogItem: "hardware" },
    });
    expect(r.status).toBe(201);
    first = r.body;
    await open(page, `/ticket/${first.id}`);
    await expect(page.locator("[aria-current=step]")).toHaveText("Approvazione del responsabile");
    await expect(page.locator("main")).toContainText("In attesa di «Approvazione del responsabile»");

    await page.reload();
    const bell = page.getByRole("button", { name: /Notifiche, \d+ da leggere/ });
    await expect(bell).toBeVisible();
    await bell.click();
    await page.getByRole("dialog", { name: "Notifiche" }).getByText(`Approvazione richiesta: ${first.key}`).first().click();
    await expect(page).toHaveURL(/#\/approvazioni/);
    const card = page.locator("main section", { hasText: first.title });
    await card.getByLabel(/Commento/).fill("Ok, budget disponibile");
    await card.getByRole("button", { name: "Approva" }).click();
    await expect(page.locator("main section", { hasText: first.title })).toContainText("Approvata da Giulia Ferri");

    await open(page, `/ticket/${first.id}`);
    await expect(page.locator("[aria-current=step]")).toHaveText("Triage");
    await expect(page.locator("main")).toContainText("approvata da Giulia Ferri");
  });

  await test.step("posta in uscita: richiesta al manager ed esito al richiedente", async () => {
    await open(page, "/admin/posta");
    const main = page.locator("main");
    await expect(main).toContainText(`Approvazione richiesta: ${first.key}`);
    await expect(main).toContainText(`${first.key} approvata`);
    await expect(main).toContainText("anna.rossi@example.com");
  });

  await test.step("il manager respinge dal link dell'email, senza accedere", async () => {
    const r = await api(page, "POST", "/tickets", { type: "request", title: `Secondo monitor ${tag}`, requester: "Anna Rossi", category: "Postazioni di lavoro", fields: { catalogItem: "hardware" } });
    const second = r.body;
    const box = await api(page, "GET", "/admin/outbox");
    const mail = box.body.items.find((e) => e.subject.includes(`Approvazione richiesta: ${second.key}`));
    const link = mail.body.match(/https?:\/\/\S+#\/approvazione\/\S+/)[0];
    const token = link.split("#/approvazione/")[1];

    const ctx = await browser.newContext();
    const guest = await ctx.newPage();
    await guest.goto(`/#/approvazione/${token}`);
    await expect(guest.getByRole("heading", { name: second.title })).toBeVisible();
    await guest.getByLabel(/Commento/).fill("Già assegnato a inizio anno");
    await guest.getByRole("button", { name: "Respingi" }).click();
    await expect(guest.getByText(/Respinta da Giulia Ferri/)).toBeVisible();
    await guest.reload();
    await expect(guest.getByText(/Respinta da Giulia Ferri/)).toBeVisible();
    await guest.goto("/#/approvazione/00000000-0000-4000-8000-000000000001.nonvalido");
    await expect(guest.getByText("Il link non è valido")).toBeVisible();
    await ctx.close();

    const t = await api(page, "GET", `/tickets/${second.id}`);
    expect(t.body.stage).toBe("rejected");
    expect(t.body.status).toBe("closed");
    const again = await api(page, "POST", `/approvals/token/${token}/decision`, { approve: true, comment: "" });
    expect(again.status).toBe(409);
  });

  await test.step("un nuovo workflow disegnato da zero funziona davvero", async () => {
    await open(page, "/admin/workflow");
    await page.getByRole("button", { name: "Nuovo workflow" }).click();
    await page.getByLabel("Nome del workflow").fill(`Problem in nota ${tag}`);
    await page.getByTestId("node-trigger").click();
    await page.getByLabel("Tipo di ticket").selectOption("problem");
    // Clicking a step adds it after the selected one, already connected.
    await page.getByRole("button", { name: "Nota interna" }).click();
    await page.getByLabel("Testo della nota").fill("Aperto il problem {{ticket.key}}: avvisare il CAB");
    await page.getByRole("button", { name: "Condizione" }).click();
    await expect(page.locator(".react-flow__edge")).toHaveCount(2);
    // A condition with no exits can still be saved as a draft, then removed.
    await page.getByRole("button", { name: "Elimina passo" }).click();
    await page.getByRole("switch", { name: "Attivo" }).click();
    await page.getByRole("button", { name: "Salva workflow" }).click();
    await expect(page.getByText("Workflow salvato e attivo")).toBeVisible();
    await expect(page).toHaveURL(/#\/admin\/workflow\/[0-9a-f-]{36}$/);

    const r = await api(page, "POST", "/tickets", { type: "problem", title: `Lentezza ricorrente ${tag}`, category: "Applicazioni" });
    const t = await api(page, "GET", `/tickets/${r.body.id}`);
    expect(t.body.comments.map((c) => c.body)).toContain(`Aperto il problem ${r.body.key}: avvisare il CAB`);

    await page.reload();
    await expect(page.locator("main")).toContainText(r.body.key);
    await expect(page.locator("main")).toContainText("Completata");
  });

  await test.step("un workflow attivo incompleto non si salva", async () => {
    await open(page, "/admin/workflow/nuovo");
    await page.getByLabel("Nome del workflow").fill(`Incompleto ${tag}`);
    await page.getByRole("button", { name: "Approvazione" }).click();
    await page.getByRole("switch", { name: "Attivo" }).click();
    await page.getByRole("button", { name: "Salva workflow" }).click();
    await expect(page.getByText(/indica l'email di chi approva/)).toBeVisible();
  });

  errors.check();
});

test("automazioni e approvazioni su telefono", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await signIn(page, "admin");
  await open(page, "/admin/workflow");
  await page.locator("main a", { hasText: "Richiesta asset aziendale" }).click();
  await expect(page.getByTestId("node-trigger")).toBeVisible();
  await noHorizontalScroll(page);
  await open(page, "/approvazioni");
  await expect(page.locator("main h1")).toContainText("Approvazioni");
  await noHorizontalScroll(page);
});
