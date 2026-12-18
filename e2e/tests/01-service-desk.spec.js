// The everyday work of the service desk on the demo data: search, the
// assistant, replies and notes, the survey, new tickets and the admin console.
const { test, expect } = require("@playwright/test");
const { signIn, open, walk, watchErrors } = require("./helpers");

test("service desk: ricerca, assistente, ticket e console admin", async ({ page }) => {
  const errors = watchErrors(page);
  await signIn(page, "admin");
  await expect(page.getByText("Da gestire adesso")).toBeVisible();

  await test.step("niente voci segnaposto e font Inter", async () => {
    await expect(page.getByText("presto")).toHaveCount(0);
    expect(await page.evaluate(() => getComputedStyle(document.body).fontFamily)).toMatch(/^Inter/);
  });

  await test.step("ricerca globale: ticket, categorie, persone e codici", async () => {
    const dialog = page.getByRole("dialog");
    await page.keyboard.press("Control+k");
    await page.keyboard.type("vpn");
    await expect(dialog.getByText("La VPN non si connette")).toBeVisible();
    await expect(dialog.getByText("Rete e VPN")).toBeVisible();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(/#\/ticket\//);

    await page.getByRole("button", { name: "Cerca", exact: true }).click();
    await page.keyboard.type("irene");
    await dialog.getByText("Irene Vitale").click();
    await expect(page).toHaveURL(/#\/ticket\?/);
    await expect(page.getByRole("heading", { name: "Ticket", exact: true })).toBeVisible();
    await expect(page.locator("main ul")).toContainText("Irene");

    await page.getByRole("button", { name: "Cerca", exact: true }).click();
    await page.keyboard.type("attivita senza risultati xyz");
    await expect(page.getByText("Nessun risultato")).toBeVisible();
    await page.keyboard.press("Escape");

    await page.getByRole("button", { name: "Cerca", exact: true }).click();
    await page.keyboard.type("INC-5");
    await expect(dialog.getByText(/stampante/)).toBeVisible();
    await page.keyboard.press("Escape");
  });

  await test.step("assistente, risposta, nota, assegnazione, risoluzione e questionario", async () => {
    await open(page, "/ticket?f=all&q=vpn");
    await page.locator("main ul li a").first().click();
    await page.getByRole("button", { name: /Suggerisci/ }).click();
    const apply = page.getByRole("button", { name: /Applica e invia risposta/ });
    await expect(apply).toBeEnabled({ timeout: 15_000 });
    await page.waitForTimeout(2500); // the reply is typed out before it can be sent
    await apply.click();
    const main = page.locator("main");
    await expect(main).toContainText("Rete e VPN");
    await expect(main).toContainText("Risposta al richiedente");
    await expect(main).toContainText("Preso in carico da Giulia Ferri");

    await page.getByRole("button", { name: /Nota interna/ }).click();
    await page.getByLabel("Nota interna").fill("Verificato il server RADIUS.");
    await page.getByRole("button", { name: /Salva nota/ }).click();
    await expect(main).toContainText("Verificato il server RADIUS.");

    await page.getByLabel("Assegnato a").selectOption({ label: "Marta Colombo · Reti" });
    await expect(page.getByLabel("Assegnato a")).toHaveValue("Marta Colombo");

    // Triage and diagnosis of the ITIL incident process, then the resolution from the page.
    const id = page.url().split("/ticket/")[1];
    await walk(page, id, [
      { stage: "triage" },
      { fields: { impact: "2", urgency: "2", group: "Reti" } },
      { stage: "diagnosis", answers: { d_sr: "no" } },
      { fields: { symptoms: "Errore di autenticazione dopo il cambio password" } },
      { stage: "investigation", answers: { d_func: "no", d_info: "no" } },
    ]);
    await page.reload();
    await page.getByRole("button", { name: "Risoluzione" }).click();
    const entry = page.getByRole("dialog", { name: "Per passare a Risoluzione" });
    await entry.getByLabel("Codice di chiusura").selectOption("solved");
    await entry.getByLabel("Soluzione applicata").fill("Sincronizzata la password sul RADIUS.");
    await entry.getByRole("button", { name: /Conferma e passa a Risoluzione/ }).click();
    await expect(page.locator("[aria-current=step]")).toHaveText("Risoluzione");
    await page.getByRole("button", { name: "5 su 5" }).click();
    const survey = page.locator("form", { has: page.getByRole("button", { name: "5 su 5" }) });
    await survey.getByRole("button", { name: "Invia risposta", exact: true }).click();
    await expect(main).toContainText("Aggiorna risposta");
  });

  await test.step("nuovo ticket", async () => {
    await open(page, "/nuovo");
    await page.getByPlaceholder("Es. La VPN non si connette").fill("Monitor sfarfalla");
    await page.getByRole("button", { name: "Crea ticket" }).click();
    await expect(page.locator("main h1")).toContainText("Monitor sfarfalla");
  });

  await test.step("console admin: organizzazione, categorie, persone, registro", async () => {
    await open(page, "/admin/generale");
    await page.locator("main input").first().fill("Nordest Servizi IT Srl");
    await page.getByRole("button", { name: "Salva modifiche" }).click();
    await expect(page.locator("aside")).toContainText("Nordest Servizi IT Srl");

    await open(page, "/admin/categorie");
    await page.getByRole("button", { name: /Nuova categoria/ }).click();
    await page.locator("main input").first().fill("Telefonia");
    await page.getByRole("button", { name: "Salva", exact: true }).click();
    await expect(page.locator("main")).toContainText("Telefonia");
    await page.locator('li:has-text("Telefonia") button[aria-label=Elimina]').click();
    await expect(page.locator("main")).not.toContainText("Telefonia");

    await open(page, "/admin/persone");
    await page.getByRole("button", { name: /Aggiungi persona/ }).click();
    await page.locator("main input").nth(0).fill("Paolo Neri");
    await page.locator("main input").nth(1).fill("paolo.neri@example.com");
    await page.locator("main input").nth(2).fill("Reti");
    await page.getByRole("button", { name: "Salva", exact: true }).click();
    await expect(page.locator("main")).toContainText("paolo.neri@example.com");

    await open(page, "/admin/audit");
    await expect(page.locator("main")).toContainText("ha salvato una persona");
  });

  errors.check();
});
