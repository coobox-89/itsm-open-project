// Contracts and reports: fields of the desk's own on the ticket forms, an
// SLA plan for a customer company, the team report with its CSV, views
// shared with the team and incidents opened by a monitoring system.
const { test, expect } = require("@playwright/test");
const { signIn, open, api, watchErrors } = require("./helpers");

const tag = Date.now().toString(36);

test("campi personalizzati, piani SLA, report, viste del team e allarmi", async ({ page, browser }) => {
  const errors = watchErrors(page, /40[134]|422/);
  await signIn(page, "admin");
  const field = `Reparto ${tag}`;
  const company = `Cliente ${tag}`;
  const plan = `H24 ${tag}`;

  await test.step("un campo personalizzato compare nel modulo del ticket", async () => {
    await open(page, "/admin/campi");
    await page.getByRole("button", { name: "Nuovo campo" }).click();
    await page.getByLabel("Nome del campo").fill(field);
    await page.getByLabel("Tipo di campo").selectOption("select");
    await page.getByRole("textbox", { name: /^Scelte/ }).fill("Vendite\namm = Amministrazione");
    await page.getByRole("group", { name: "Tipi di ticket" }).getByRole("button", { name: "Incident" }).click();
    await page.getByRole("button", { name: "Salva", exact: true }).click();
    await expect(page.locator("li", { hasText: field })).toContainText("Elenco di scelte (2 scelte) · Incident");

    // The forms read the workflows when the app starts.
    await open(page, "/nuovo");
    await page.getByPlaceholder("Es. La VPN non si connette").fill(`Stampante ${tag}`);
    await page.getByLabel(field).selectOption({ label: "Amministrazione" });
    await page.getByRole("button", { name: "Crea ticket" }).click();
    await expect(page.locator("main h1")).toContainText(`Stampante ${tag}`);
    const id = page.url().split("/ticket/")[1];
    const t = (await api(page, "GET", `/tickets/${id}`)).body;
    expect(t.fields[`x_reparto_${tag}`]).toBe("amm");
    const bad = await api(page, "POST", "/tickets", { title: "Valore sbagliato", fields: { [`x_reparto_${tag}`]: "marketing" } });
    expect(bad.status).toBe(422);
  });

  await test.step("un piano SLA per il contratto di un'azienda", async () => {
    expect((await api(page, "POST", "/admin/organizations", { name: company, active: true })).status).toBe(201);
    await open(page, "/admin/sla");
    await page.getByRole("button", { name: "Nuovo piano" }).click();
    await page.getByLabel("Nome del piano").fill(plan);
    const days = page.getByRole("group", { name: "Giorni di servizio" });
    for (const d of ["Sab", "Dom"]) if ((await days.getByRole("button", { name: d }).getAttribute("aria-pressed")) !== "true") await days.getByRole("button", { name: d }).click();
    await page.getByLabel("Apertura", { exact: true }).last().fill("00:00");
    await page.getByLabel("Chiusura", { exact: true }).last().fill("23:59");
    await page.getByLabel("Obiettivo P3 (ore lavorative)").fill("6");
    await page.getByRole("group", { name: "Aziende sul piano" }).getByRole("button", { name: company }).click();
    await page.getByRole("button", { name: "Salva", exact: true }).click();
    await expect(page.locator("li", { hasText: plan })).toContainText(company);

    const t = (await api(page, "POST", "/tickets", { title: `Server fermo ${tag}`, organization: company, requester: "Anna Rossi" })).body;
    expect(t.slaPlan).toBe(plan);
    expect(t.sla.targetMinutes).toBe(360);
    await open(page, `/ticket/${t.id}`);
    await expect(page.getByLabel("Piano SLA")).toContainText(plan);
  });

  await test.step("il report del team per azienda e il CSV", async () => {
    await open(page, "/report");
    await page.getByRole("group", { name: "Raggruppa per" }).getByRole("button", { name: "Azienda" }).click();
    const row = page.getByRole("table", { name: "Ticket per gruppo" }).locator("tr", { hasText: company });
    await expect(row).toContainText("1");
    const download = page.waitForEvent("download");
    await page.getByRole("button", { name: "CSV" }).click();
    expect((await download).suggestedFilename()).toMatch(/^ticket-organization-.*\.csv$/);
  });

  await test.step("una vista condivisa con il team", async () => {
    await open(page, "/ticket?f=open");
    await page.getByRole("button", { name: "Salva questa vista" }).click();
    await page.getByLabel("Nome della vista").fill(`Team ${tag}`);
    await page.getByLabel("Condividi con il team").check();
    await page.getByRole("button", { name: "Salva", exact: true }).click();
    await expect(page.getByText(`Vista "Team ${tag}" condivisa con il team`)).toBeVisible();

    const ctx = await browser.newContext();
    const agent = await ctx.newPage();
    await signIn(agent, "agent");
    await open(agent, "/ticket");
    await expect(agent.getByRole("button", { name: `Team ${tag}` })).toBeVisible();
    await expect(agent.getByRole("button", { name: `Elimina la vista Team ${tag}` })).toHaveCount(0);
    const req = await browser.newContext();
    const rp = await req.newPage();
    await signIn(rp, "requester");
    expect((await api(rp, "GET", "/views")).body.items.map((v) => v.name)).not.toContain(`Team ${tag}`);
    await ctx.close();
    await req.close();
  });

  await test.step("un allarme apre un incident, si ripete e rientra", async () => {
    const alarm = { key: `web01/disco/${tag}`, title: `Disco pieno su web01 ${tag}`, severity: "critical", ci: "web01", source: "Zabbix" };
    const first = (await api(page, "POST", "/alarms", alarm)).body.items[0];
    expect(first.action).toBe("opened");
    const again = (await api(page, "POST", "/alarms", alarm)).body.items[0];
    expect(again).toMatchObject({ action: "repeated", ticketId: first.ticketId });
    const t = (await api(page, "GET", `/tickets/${first.ticketId}`)).body;
    expect(t.priority).toBe(1);
    expect(t.channel).toBe("event");
    await open(page, `/ticket/${first.ticketId}`);
    await expect(page.locator("main").getByText("allarme", { exact: true }).first()).toBeVisible();
    await expect(page.locator("main")).toContainText("L'allarme si è ripetuto");

    // Alertmanager sends its own format.
    const am = { status: "firing", alerts: [{ status: "firing", fingerprint: tag, labels: { alertname: "HostDown", instance: `db02-${tag}`, severity: "warning" }, annotations: { summary: `db02 non risponde ${tag}` } }] };
    const opened = (await api(page, "POST", "/alarms", am)).body.items[0];
    expect(opened.action).toBe("opened");
    am.alerts[0].status = "resolved";
    const back = (await api(page, "POST", "/alarms", am)).body.items[0];
    expect(back).toMatchObject({ action: "recovered", ticketId: opened.ticketId, resolved: true });
    expect((await api(page, "GET", `/tickets/${opened.ticketId}`)).body.status).toBe("resolved");
  });

  for (const f of (await api(page, "GET", "/admin/custom-fields")).body.items.filter((f) => f.label === field)) await api(page, "DELETE", `/admin/custom-fields/${f.id}`);
  for (const p of (await api(page, "GET", "/admin/sla-plans")).body.items.filter((p) => p.name === plan)) await api(page, "DELETE", `/admin/sla-plans/${p.id}`);
  for (const v of (await api(page, "GET", "/views")).body.items.filter((v) => v.name === `Team ${tag}`)) await api(page, "DELETE", `/views/${v.id}`);
  errors.check();
});
