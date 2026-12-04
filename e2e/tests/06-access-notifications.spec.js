// Access follows the directory (invites, roles, deactivation, forgotten
// password), the messages the platform sends by itself, the manager who
// approves, the SLA watch and the overview computed by the server.
const { test, expect } = require("@playwright/test");
const { signIn, open, api, walk, watchErrors } = require("./helpers");

const tag = Date.now().toString(36);

test("rubrica e accesso: invito, password, ruolo e disattivazione", async ({ page, browser }) => {
  const errors = watchErrors(page, /401|422/);
  await signIn(page, "admin");
  const email = `nuovo.${tag}@example.com`;
  const name = `Nadia Nuova ${tag}`;
  let person;

  await test.step("una persona aggiunta in rubrica va invitata, poi può entrare", async () => {
    await open(page, "/admin/persone");
    await page.getByRole("button", { name: "Aggiungi persona" }).click();
    await page.locator("label", { hasText: "Nome e cognome" }).locator("input").fill(name);
    await page.locator("label", { hasText: /^Email/ }).locator("input").fill(email);
    await page.locator("label", { hasText: /^Team/ }).locator("input").fill("Reti");
    await page.locator("label", { hasText: "Responsabile" }).locator("select").selectOption("Giulia Ferri");
    await page.getByRole("button", { name: "Salva" }).click();
    const row = page.locator("tr", { hasText: email });
    await expect(row).toContainText("Da invitare");
    await row.getByRole("button", { name: "Invia invito" }).click();
    await expect(page.getByRole("status").filter({ hasText: `Invito per ${name}` })).toBeVisible();
    person = (await api(page, "GET", "/people")).body.items.find((p) => p.email === email);
    expect(person.manager).toBe("Giulia Ferri");
    expect(person.access).toBe("invited");
  });

  const link = await page.getByLabel("Link di invito").inputValue();
  expect(link).toContain("/#/password/");
  const outbox = (await api(page, "GET", "/admin/outbox")).body.items;
  expect(outbox.find((m) => m.recipient === email && m.subject === "Il tuo accesso ad Alveo").body).toContain(link);

  const ctx = await browser.newContext();
  const guest = await ctx.newPage();
  const guestErrors = watchErrors(guest, /401|422/);
  await test.step("dal link sceglie la password ed entra come agente", async () => {
    await guest.goto(link.replace(/^https?:\/\/[^/]+/, ""));
    await expect(guest.getByRole("heading", { name: /Benvenuto, Nadia/ })).toBeVisible();
    await guest.getByLabel("Password", { exact: true }).fill("una-password-sicura");
    await guest.getByLabel("Ripeti la password").fill("una-password-sicura");
    await guest.getByRole("button", { name: "Salva ed entra" }).click();
    await expect(guest.getByText("Console admin")).toHaveCount(0);
    await expect(guest.locator("aside")).toContainText(name);
    await expect(guest.locator("aside")).toContainText("Agente");
    // The link works once.
    const again = await guest.request.get("/api/v1/auth/password/" + link.split("/#/password/")[1]);
    expect(again.status()).toBe(422);
  });

  await test.step("con email e password entra di nuovo", async () => {
    const r = await guest.request.post("/api/v1/auth/login", { data: { email, password: "una-password-sicura" } });
    expect(r.status()).toBe(200);
  });

  await test.step("il ruolo cambiato dalla rubrica vale subito", async () => {
    const r = await api(page, "PUT", `/admin/people/${person.id}`, { ...person, role: "requester", access: undefined, open: undefined });
    expect(r.status).toBe(200);
    expect(r.body.access).toBe("active");
    await guest.reload();
    await expect(guest.locator("aside")).toContainText("Richiedente");
  });

  await test.step("disattivare la persona le toglie l'accesso", async () => {
    const r = await api(page, "PUT", `/admin/people/${person.id}`, { ...person, role: "requester", active: false, access: undefined, open: undefined });
    expect(r.status).toBe(200);
    const login = await guest.request.post("/api/v1/auth/login", { data: { email, password: "una-password-sicura" } });
    expect(login.status()).toBe(403);
  });

  await test.step("password dimenticata: stessa risposta per ogni indirizzo", async () => {
    await guest.goto("/");
    await guest.evaluate(() => sessionStorage.clear());
    await guest.reload();
    await guest.getByRole("button", { name: "Password dimenticata?" }).click();
    await guest.getByLabel("Email").fill(`nessuno.${tag}@example.com`);
    await guest.getByRole("button", { name: "Mandami il link" }).click();
    await expect(guest.getByRole("status")).toContainText("Se l'indirizzo ha un account");
  });

  await test.step("non si può togliere l'ultimo amministratore", async () => {
    const people = (await api(page, "GET", "/people")).body.items;
    const giulia = people.find((p) => p.email === "giulia.ferri@example.com");
    const r = await api(page, "PUT", `/admin/people/${giulia.id}`, { ...giulia, role: "agent", access: undefined, lastLoginAt: undefined, open: undefined });
    expect(r.status).toBe(422);
    expect(r.body.error).toContain("almeno un amministratore");
  });
  guestErrors.check();
  errors.check();
  await ctx.close();
});

test("comunicazioni automatiche, responsabile che approva, SLA e panoramica", async ({ page }) => {
  const errors = watchErrors(page, /422/);
  await signIn(page, "admin");

  let t;
  await test.step("il richiedente riceve la conferma e le risposte pubbliche, non le note", async () => {
    const r = await api(page, "POST", "/tickets", { type: "incident", title: `Stampante bloccata ${tag}`, requester: "Federica Conti", category: "Stampanti" });
    expect(r.status).toBe(201);
    t = r.body;
    await api(page, "POST", `/tickets/${t.id}/comments`, { kind: "note", body: "Nota solo per noi" });
    await api(page, "POST", `/tickets/${t.id}/comments`, { kind: "reply", body: "Stiamo arrivando con il toner" });
    const mails = (await api(page, "GET", "/admin/outbox")).body.items.filter((m) => m.ticketId === t.id && m.recipient === "federica.conti@example.com");
    expect(mails.map((m) => m.subject)).toEqual(expect.arrayContaining([`Abbiamo ricevuto la tua richiesta ${t.key}`, `Aggiornamento su ${t.key}: ${t.title}`]));
    expect(mails.some((m) => m.body.includes("Nota solo per noi"))).toBe(false);
    expect(mails.find((m) => m.subject.startsWith("Aggiornamento")).body).toContain("Stiamo arrivando con il toner");
  });

  await test.step("l'assegnatario è avvisato nella campanella e per email", async () => {
    const r = await api(page, "PATCH", `/tickets/${t.id}`, { assignee: "Luca Bassi" });
    expect(r.status).toBe(200);
    const mails = (await api(page, "GET", "/admin/outbox")).body.items.filter((m) => m.ticketId === t.id && m.recipient === "luca.bassi@example.com");
    expect(mails.map((m) => m.subject)).toContain(`Ti è stato assegnato ${t.key}`);
    await signIn(page, "agent");
    const n = (await api(page, "GET", "/notifications")).body.items;
    expect(n.some((x) => x.title === `Ti è stato assegnato ${t.key}`)).toBe(true);
  });

  await test.step("la risposta del richiedente arriva all'assegnatario", async () => {
    await signIn(page, "admin");
    // Federica is not a demo account: her reply comes through the requester demo account on her own ticket.
    const own = await api(page, "POST", "/tickets", { type: "incident", title: `Mouse ${tag}`, requester: "Anna Rossi", assignee: "Luca Bassi" });
    await signIn(page, "requester");
    const r = await api(page, "POST", `/tickets/${own.body.id}/comments`, { kind: "reply", body: "Ancora rotto, grazie" });
    expect(r.status).toBe(201);
    await signIn(page, "agent");
    const n = (await api(page, "GET", "/notifications")).body.items;
    expect(n.some((x) => x.title === `Nuova risposta del richiedente su ${own.body.key}`)).toBe(true);
  });

  await test.step("la risoluzione arriva al richiedente con il questionario", async () => {
    await signIn(page, "admin");
    // Triage, then the major incident route straight to the resolution.
    await walk(page, t.id, [
      { stage: "triage" },
      { take: true, category: "Stampanti", fields: { group: "Service Desk", impact: "1", urgency: "1" } },
      { stage: "major", answers: { d_sr: "no" } },
      { stage: "resolved", fields: { resolutionCode: "solved", resolution: "Toner sostituito" } },
    ]);
    const ticket = (await api(page, "GET", `/tickets/${t.id}`)).body;
    expect(ticket.status).toBe("resolved");
    const mails = (await api(page, "GET", "/admin/outbox")).body.items.filter((m) => m.ticketId === t.id);
    expect(mails.some((m) => m.subject === `Risolto: ${t.key} ${t.title}`)).toBe(true);
  });

  await test.step("approva il responsabile del richiedente indicato in rubrica", async () => {
    const people = (await api(page, "GET", "/people")).body.items;
    const federica = people.find((p) => p.email === "federica.conti@example.com");
    const r = await api(page, "PUT", `/admin/people/${federica.id}`, { ...federica, manager: "Marta Colombo", access: undefined, lastLoginAt: undefined, open: undefined });
    expect(r.status).toBe(200);
    const req = await api(page, "POST", "/tickets", { type: "request", title: `Monitor ${tag}`, requester: "Federica Conti", category: "Postazioni di lavoro", fields: { catalogItem: "hardware" } });
    expect(req.status).toBe(201);
    const runs = (await api(page, "GET", `/tickets/${req.body.id}/automations`)).body;
    const approvals = runs.approvals ?? [];
    expect(approvals.map((a) => a.approverEmail)).toContain("marta.colombo@example.com");
  });

  await test.step("la panoramica conta tutti i ticket sul server", async () => {
    const s = (await api(page, "GET", "/stats")).body;
    const p = (await api(page, "GET", "/tickets?view=open&limit=1")).body;
    expect(s.open).toBe(p.counts.open);
    expect(s.atRisk).toBe(p.counts.at_risk);
    expect(s.breached).toBe(p.counts.breached);
    expect(s.ok + s.atRisk + s.breached + s.paused).toBe(s.open);
    await open(page, "/");
    await expect(page.locator("main button", { hasText: "Ticket aperti" })).toContainText(String(s.open));
  });

  await test.step("la home del richiedente porta ad aprire un ticket e mostra i suoi", async () => {
    await signIn(page, "requester");
    await open(page, "/");
    await expect(page.getByRole("heading", { name: "Come possiamo aiutarti?" })).toBeVisible();
    await expect(page.getByText("Squadra")).toHaveCount(0);
    await expect(page.getByText("Le tue richieste")).toBeVisible();
    await page.getByText("Richiedi qualcosa").click();
    await expect(page.getByText("Scheda Service request")).toBeVisible();
  });
  errors.check();
});
