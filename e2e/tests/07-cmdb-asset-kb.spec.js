// CMDB, asset management and knowledge base: the pages of the service desk,
// their links to tickets and what requesters see of them.
const { test, expect } = require("@playwright/test");
const { signIn, open, api, watchErrors, noHorizontalScroll } = require("./helpers");

const tag = Date.now().toString(36).toUpperCase();

async function ticketByTitle(page, title) {
  const r = await api(page, "GET", "/tickets?view=all&limit=50&q=" + encodeURIComponent(title));
  return r.body.items.find((t) => t.title === title);
}

test("CMDB: impatto di un guasto, nuovo CI e relazioni", async ({ page }) => {
  const errors = watchErrors(page);
  await signIn(page, "agent");

  await test.step("la CMDB elenca i configuration item demo con i conteggi per tipo", async () => {
    await page.getByRole("link", { name: "CMDB" }).click();
    await expect(page.getByRole("heading", { name: "CMDB" })).toBeVisible();
    await expect(page.getByRole("button", { name: /^Servizio di business \d+/ })).toBeVisible();
    await page.getByLabel("Cerca nella CMDB").fill("SRV-DB");
    await page.getByRole("link", { name: /SRV-DB-01/ }).click();
  });

  await test.step("il database impatta l'applicazione e il servizio Gestionale", async () => {
    const impact = page.getByRole("region", { name: "Analisi d'impatto" });
    await expect(impact).toContainText("Impatta 2 elementi");
    await expect(impact).toContainText("Gestionale");
    await expect(impact.getByRole("link", { name: /ESX-CLUSTER-01/ })).toBeVisible();
    await expect(page.getByText("PostgreSQL 15")).toBeVisible();
  });

  await test.step("un nuovo CI con attributi e una relazione verso il database", async () => {
    await open(page, "/cmdb/nuovo");
    await page.locator("label", { hasText: /^Nome/ }).locator("input").fill(`APP-REPORT-${tag}`);
    await page.locator("label", { hasText: /^Tipo/ }).locator("select").selectOption("application");
    await page.locator("label", { hasText: /^Criticità/ }).locator("select").selectOption("2");
    await page.getByLabel("Nome attributo 1").fill("Versione");
    await page.getByLabel("Valore attributo 1").fill("3.2");
    await page.getByRole("button", { name: "Registra" }).click();
    await expect(page.getByRole("heading", { name: `APP-REPORT-${tag}`, exact: true })).toBeVisible();
    await expect(page.getByText("3.2", { exact: true })).toBeVisible();
    await page.getByLabel("Elemento da collegare").fill("SRV-DB-01");
    await page.getByRole("option", { name: /SRV-DB-01/ }).click();
    await expect(page.locator("li", { hasText: "dipende da" }).filter({ hasText: "SRV-DB-01" })).toBeVisible();
    await expect(page.getByRole("region", { name: "Analisi d'impatto" })).toContainText("SRV-DB-01");
  });

  await test.step("ora anche il report dipende dal database", async () => {
    await page.getByRole("link", { name: /SRV-DB-01/ }).first().click();
    await expect(page.getByRole("region", { name: "Analisi d'impatto" })).toContainText(`APP-REPORT-${tag}`);
  });
  errors.check();
});

test("asset: registro, assegnazione, storico e collegamento al CI", async ({ page }) => {
  const errors = watchErrors(page);
  await signIn(page, "agent");
  await open(page, "/asset");
  await expect(page.getByRole("heading", { name: "Asset" })).toBeVisible();
  await expect(page.getByText("Valore d'acquisto degli asset attivi")).toBeVisible();

  await test.step("il filtro garanzia in scadenza trova il firewall", async () => {
    await page.getByRole("button", { name: /^Garanzia in scadenza \d+$/ }).click();
    await expect(page.getByRole("link", { name: /FortiGate 100F/ })).toBeVisible();
  });

  await test.step("un asset nuovo prende il codice in automatico e si assegna", async () => {
    await open(page, "/asset/nuovo");
    await page.locator("label", { hasText: /^Nome/ }).locator("input").fill(`Portatile ${tag}`);
    await page.locator("label", { hasText: "Numero di serie" }).locator("input").fill(`SN-${tag}`);
    await page.locator("label", { hasText: "Costo" }).locator("input").fill("1150");
    await page.getByLabel("Configuration item dell'asset").fill("ESX");
    await page.getByRole("option", { name: /ESX-CLUSTER-01/ }).click();
    await page.getByRole("button", { name: "Registra" }).click();
    await expect(page.getByRole("heading", { name: `Portatile ${tag}` })).toBeVisible();
    await expect(page.getByText(/AST-\d{5}/).first()).toBeVisible();
    await expect(page.getByText("ESX-CLUSTER-01").first()).toBeVisible();
    await page.getByLabel("Assegna a").fill("Marta Colombo");
    await page.getByRole("button", { name: "Assegna", exact: true }).click();
    await expect(page.getByText("Assegnato a Marta Colombo").first()).toBeVisible();
    await expect(page.getByText("In uso").first()).toBeVisible();
    await page.getByRole("button", { name: /Restituito da Marta/ }).click();
    await expect(page.getByText("Restituito da Marta Colombo")).toBeVisible();
    await expect(page.getByText("In magazzino").first()).toBeVisible();
  });
  await noHorizontalScroll(page);
  errors.check();
});

test("ticket: CI collegato con impatto, asset del richiedente, articoli suggeriti nella risposta", async ({ page }) => {
  const errors = watchErrors(page);
  await signIn(page, "agent");
  const t = await ticketByTitle(page, "Gestionale fermo per tutta la sede di Bologna");
  await open(page, "/ticket/" + t.id);

  await test.step("il pannello CMDB mostra il servizio impattato e l'altro ticket sullo stesso CI", async () => {
    const panel = page.getByRole("region", { name: "Configuration item e asset" });
    await expect(panel.getByRole("link", { name: "SRV-DB-01" })).toBeVisible();
    await expect(panel).toContainText("servizi: Gestionale");
    await expect(panel).toContainText(/Altri \d+ ticket aperti su questo elemento/);
  });

  await test.step("l'articolo dell'errore noto è collegato e finisce nella nota", async () => {
    const k = page.getByRole("region", { name: "Knowledge base" });
    await expect(k).toContainText("Gestionale: timeout dopo i rilasci serali");
    await k.getByRole("button", { name: /Usa nella nota/ }).first().click();
    await expect(page.getByLabel("Nota interna")).toHaveValue(/max_connections/);
  });

  await test.step("un dispositivo del richiedente si collega con un clic", async () => {
    const vpn = await ticketByTitle(page, "La VPN non si connette da stamattina");
    await open(page, "/ticket/" + vpn.id);
    const panel = page.getByRole("region", { name: "Configuration item e asset" });
    await expect(panel.getByRole("link", { name: /Accesso remoto VPN/ })).toBeVisible();
    await expect(panel.getByRole("link", { name: /Dell Latitude 7440/ })).toBeVisible();
    const k = page.getByRole("region", { name: "Knowledge base" });
    await expect(k).toContainText("VPN: errore di autenticazione dopo il cambio della password");
  });

  await test.step("dalla soluzione di un ticket nasce un articolo collegato", async () => {
    const monitor = await ticketByTitle(page, "Monitor esterno non rilevato dopo l'aggiornamento");
    await open(page, "/ticket/" + monitor.id);
    await page.getByRole("button", { name: "Scrivi la soluzione come articolo" }).click();
    await expect(page.getByText(/Scritto a partire da INC-\d+/)).toBeVisible();
    const title = page.locator("label", { hasText: /^Titolo/ }).locator("input");
    await expect(title).toHaveValue("Monitor esterno non rilevato dopo l'aggiornamento");
    await title.fill(`Driver video sostituito ${tag}`);
    await expect(page.locator("label", { hasText: /^Testo/ }).locator("textarea")).toHaveValue(/Reinstallato il driver/);
    await page.getByRole("button", { name: "Pubblica" }).click();
    await expect(page.getByRole("heading", { name: `Driver video sostituito ${tag}` })).toBeVisible();
    await expect(page.getByText(/INC-\d+/).first()).toBeVisible();
  });
  errors.check();
});

test("knowledge base: ricerca, voto e versioni; il richiedente vede solo le guide pubbliche", async ({ page, browser }) => {
  const errors = watchErrors(page);
  await signIn(page, "agent");
  await open(page, "/kb");
  await page.getByLabel("Cerca nella knowledge base").fill("password vpn");
  await page.getByRole("link", { name: /VPN: errore di autenticazione/ }).click();
  await expect(page.getByRole("heading", { name: /VPN: errore di autenticazione/ })).toBeVisible();
  await expect(page.getByRole("listitem").filter({ hasText: "Cancella la password salvata" })).toBeVisible();
  await page.getByRole("button", { name: "Sì" }).click();
  await expect(page.getByText(/100% \(1 voti\)/)).toBeVisible();

  await page.getByRole("button", { name: "Modifica" }).click();
  await page.locator("label", { hasText: /^In breve/ }).locator("textarea").fill(`Aggiorna la password salvata nel client VPN. ${tag}`);
  await page.getByRole("button", { name: "Salva e pubblica" }).click();
  await expect(page.getByText(`Aggiorna la password salvata nel client VPN. ${tag}`)).toBeVisible();
  await expect(page.getByText(/^v2$/)).toBeVisible();
  errors.check();

  const ctx = await browser.newContext();
  const req = await ctx.newPage();
  const reqErrors = watchErrors(req, /404/);
  await signIn(req, "requester");
  await test.step("il richiedente non vede CMDB e asset, ma la knowledge base sì", async () => {
    await expect(req.getByRole("link", { name: "Knowledge base" })).toBeVisible();
    await expect(req.getByRole("link", { name: "CMDB" })).toHaveCount(0);
    await expect(req.getByRole("link", { name: "Asset" })).toHaveCount(0);
    await open(req, "/kb");
    await expect(req.getByRole("link", { name: /Come riconoscere e segnalare un'email di phishing/ })).toBeVisible();
    await expect(req.getByText("Gestionale: timeout dopo i rilasci serali")).toHaveCount(0);
  });
  await test.step("mentre apre un ticket gli viene proposta la guida, e sceglie il suo portatile", async () => {
    await open(req, "/nuovo");
    await req.locator("label", { hasText: /^Titolo/ }).locator("input").fill("Non riesco a collegarmi alla VPN dopo il cambio password");
    const hint = req.getByRole("region", { name: "Soluzioni suggerite" });
    await expect(hint).toContainText("VPN: errore di autenticazione");
    await req.locator("label", { hasText: "Dispositivo interessato" }).locator("select").selectOption({ index: 1 });
    await req.getByRole("button", { name: "Crea ticket" }).click();
    await expect(req.getByRole("heading", { name: "Non riesco a collegarmi alla VPN dopo il cambio password" })).toBeVisible();
    await expect(req.getByRole("region", { name: "Articoli utili" })).toContainText("VPN: errore di autenticazione");
    const id = req.url().split("/ticket/")[1];
    const links = await api(page, "GET", `/tickets/${id}/cmdb`);
    expect(links.body.assets.map((a) => a.name)).toContain("Dell Latitude 7440");
  });
  await noHorizontalScroll(req);
  reqErrors.check();
  await ctx.close();
});
