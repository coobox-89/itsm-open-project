// Sign-in, registration, sessions and what each role may see.
const { test, expect } = require("@playwright/test");
const { signIn, open, watchErrors, noHorizontalScroll } = require("./helpers");

test("accesso: login, OAuth, registrazione, sessione", async ({ page }) => {
  const errors = watchErrors(page, /40[134]|409|422/);
  await page.goto("/");
  await expect(page.getByText("Bentornato")).toBeVisible();
  await expect(page).toHaveTitle("Alveo");
  await expect(page.locator('svg[aria-label^="La mascotte di Alveo"]')).toHaveCount(1);
  for (const p of ["Google", "Microsoft", "GitHub"]) await expect(page.getByRole("link", { name: `Continua con ${p}` })).toHaveCount(1);
  expect((await page.request.get("/api/v1/tickets")).status()).toBe(401);

  await test.step("OAuth con PKCE e stato legato al browser", async () => {
    const start = await page.request.get("/api/v1/auth/oauth/google/start", { maxRedirects: 0 });
    expect(start.status()).toBe(302);
    expect(start.headers()["location"]).toMatch(/^https:\/\/accounts\.google\.com\/.*code_challenge=/);
    expect(start.headers()["set-cookie"]).toContain("HttpOnly");
    const cb = await page.request.get("/api/v1/auth/oauth/google/callback?code=x&state=forged", { maxRedirects: 0 });
    expect(cb.status()).toBe(302);
    expect(decodeURIComponent(cb.headers()["location"])).toContain("#/oauth?error=");
    await open(page, "/oauth?error=" + encodeURIComponent("accesso annullato"));
    await expect(page.getByText("accesso annullato")).toBeVisible();
  });

  await test.step("credenziali errate", async () => {
    await page.getByLabel("Email").fill("nessuno@example.org");
    await page.getByLabel("Password").fill("sbagliata123");
    await page.getByRole("button", { name: "Accedi" }).click();
    await expect(page.getByRole("alert")).toContainText("non corretti");
  });

  const email = `paola.${Date.now()}@example.org`;
  await test.step("registrazione di un nuovo spazio di lavoro", async () => {
    await page.getByText("Crea uno spazio di lavoro").click();
    await page.getByLabel("Nome e cognome").fill("Paola Neri");
    await page.getByLabel("Organizzazione").fill("Officine Neri");
    await page.getByLabel("Email").fill(email);
    await page.getByLabel("Password").fill("una password lunga");
    await page.getByRole("button", { name: "Crea spazio di lavoro" }).click();
    await expect(page.getByRole("link", { name: "Console admin" })).toBeVisible();
    await expect(page.locator("aside").getByText("Paola Neri")).toHaveCount(1);
    await expect(page.locator("aside").getByText("Amministratore")).toHaveCount(1);
    await open(page, "/ticket");
    await expect(page.getByText("Nessun ticket")).toBeVisible();
    await open(page, "/admin/persone");
    await expect(page.locator("main").getByText(email)).toHaveCount(1);
  });

  await test.step("logout e nuovo accesso con password", async () => {
    await page.getByRole("button", { name: "Esci" }).click();
    await expect(page.getByText("Bentornato")).toBeVisible();
    expect(await page.evaluate(() => sessionStorage.getItem("alveo_token"))).toBeNull();
    await page.getByLabel("Email").fill(email.toUpperCase());
    await page.getByLabel("Password").fill("una password lunga");
    await page.getByRole("button", { name: "Accedi" }).click();
    await expect(page.getByRole("link", { name: "Console admin" })).toBeVisible();
    await page.reload();
    await expect(page.getByRole("link", { name: "Console admin" })).toBeVisible();
  });

  await test.step("una sessione non valida torna al login", async () => {
    await page.evaluate(() => sessionStorage.setItem("alveo_token", "scaduto"));
    await page.reload();
    await expect(page.getByText("sessione è scaduta")).toBeVisible();
  });
  errors.check();
});

test("ruoli: il richiedente vede solo i suoi ticket, l'agente non configura", async ({ page }) => {
  const errors = watchErrors(page, /40[134]|409|422/);
  await test.step("richiedente", async () => {
    await signIn(page, "requester");
    await expect(page.locator("aside").getByText("Richiedente")).toBeVisible();
    await expect(page.getByRole("link", { name: "Console admin" })).toHaveCount(0);
    await open(page, "/ticket?f=all");
    const rows = page.locator("main ul li a");
    await expect(rows.first()).toBeVisible();
    for (const t of await rows.allInnerTexts()) expect(t).toContain("Anna Rossi");
    await rows.first().click();
    await expect(page.getByLabel("Risposta")).toBeVisible();
    await expect(page.getByText("Nota interna")).toHaveCount(0);
    await expect(page.getByText("La tua richiesta")).toBeVisible();

    await open(page, "/nuovo");
    await expect(page.getByText("Assegna a")).toHaveCount(0);
    await expect(page.getByRole("button", { name: /Change/ })).toHaveCount(0);
    await page.getByPlaceholder("Es. La VPN non si connette").fill("Mouse rotto in sala riunioni");
    await page.getByRole("button", { name: "Crea ticket" }).click();
    await expect(page.getByText("La tua richiesta")).toBeVisible();
    await expect(page.locator("main").getByText("Anna Rossi").first()).toBeVisible();

    await open(page, "/admin");
    await expect(page.getByText("riservata agli amministratori")).toBeVisible();
  });

  await test.step("agente", async () => {
    await signIn(page, "agent");
    await expect(page.locator("aside").getByText("Agente")).toBeVisible();
    await expect(page.getByRole("link", { name: "Console admin" })).toHaveCount(0);
    await open(page, "/ticket");
    await expect(page.locator("main ul li a").nth(3)).toBeVisible();
  });
  errors.check();
});

test("mobile: la pagina di accesso non scorre in orizzontale", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  await expect(page.getByText("Bentornato")).toBeVisible();
  await noHorizontalScroll(page);
});
