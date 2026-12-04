// Running the desk: time worked and its report, two-step sign-in, API
// tokens, webhooks, retention and the right to be forgotten.
const crypto = require("crypto");
const { test, expect } = require("@playwright/test");
const { open, api, watchErrors } = require("./helpers");

const tag = Date.now().toString(36);

// totp computes the code of an authenticator app (RFC 6238, SHA-1, 6 digits).
function totp(secret, at = Date.now()) {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  let bits = "";
  for (const c of secret.replace(/\s/g, "").toUpperCase()) bits += alphabet.indexOf(c).toString(2).padStart(5, "0");
  const key = Buffer.from(bits.match(/.{8}/g).map((b) => parseInt(b, 2)));
  const msg = Buffer.alloc(8);
  msg.writeBigUInt64BE(BigInt(Math.floor(at / 1000 / 30)));
  const sum = crypto.createHmac("sha1", key).update(msg).digest();
  const off = sum[sum.length - 1] & 0x0f;
  return String((sum.readUInt32BE(off) & 0x7fffffff) % 1_000_000).padStart(6, "0");
}

test("tempo lavorato, verifica in due passaggi, integrazioni e privacy", async ({ page }) => {
  const errors = watchErrors(page, /40[134]|422/);
  const email = `lucia.${tag}@example.org`;
  const password = "una password molto lunga";

  // A new workspace of its own, so the second step does not touch the demo accounts.
  await page.goto("/");
  await page.evaluate(
    async ([email, password]) => {
      const r = await fetch("/api/v1/auth/register", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name: "Lucia Verdi", organization: "Verdi Impianti", email, password }),
      });
      if (!r.ok) throw new Error("register failed: " + r.status);
      const j = await r.json();
      sessionStorage.setItem("alveo_token", j.access_token);
      sessionStorage.setItem("alveo_token_expires_at", String(Date.now() + j.expires_in * 1000));
    },
    [email, password],
  );
  await page.reload();
  await expect(page.getByRole("link", { name: "Console admin" })).toBeVisible();

  const t = (await api(page, "POST", "/tickets", { type: "incident", title: `Caldaia in blocco ${tag}`, description: "Sala macchine", requester: "Lucia Verdi" })).body;

  await test.step("tempo lavorato sul ticket", async () => {
    await open(page, `/ticket/${t.id}`);
    await page.getByRole("button", { name: "Registra tempo" }).click();
    await page.getByLabel("Tempo lavorato").fill("1h30");
    await page.getByLabel("Nota").fill("Sostituito il sensore");
    await page.getByRole("button", { name: "Registra", exact: true }).click();
    await expect(page.getByLabel("Tempo totale")).toHaveText("1 h 30 min");
    await expect(page.getByLabel("Tempo registrato")).toContainText("Sostituito il sensore");
  });

  await test.step("il report del tempo e il CSV", async () => {
    await open(page, "/tempo");
    await expect(page.getByRole("table", { name: "Tempo per ticket" })).toContainText(t.key);
    await expect(page.getByRole("table", { name: "Tempo per ticket" })).toContainText("1 h 30 min");
    const download = page.waitForEvent("download");
    await page.getByRole("button", { name: "CSV" }).click();
    expect((await download).suggestedFilename()).toMatch(/\.csv$/);
  });

  let recovery = [];
  await test.step("attiva la verifica in due passaggi", async () => {
    await open(page, "/account");
    await page.getByRole("button", { name: "Attiva la verifica" }).click();
    await expect(page.getByRole("img", { name: "Codice QR da inquadrare con l'app" })).toBeVisible();
    const secret = await page.getByLabel("Chiave segreta").innerText();
    await page.getByLabel("Codice dell'app").fill("000000" === totp(secret) ? "111111" : "000000");
    await page.getByRole("button", { name: "Conferma" }).click();
    await expect(page.getByText("codice non valido")).toBeVisible();
    await page.getByLabel("Codice dell'app").fill(totp(secret));
    await page.getByRole("button", { name: "Conferma" }).click();
    const list = page.getByRole("list", { name: "Codici di recupero" });
    await expect(list.locator("li")).toHaveCount(8);
    recovery = await list.locator("li").allInnerTexts();
    await page.getByRole("button", { name: "Li ho salvati" }).click();
    await expect(page.getByText("Codici di recupero rimasti")).toContainText("8");
  });

  await test.step("l'accesso chiede il codice dopo la password", async () => {
    await page.getByRole("button", { name: "Esci" }).click();
    await page.getByLabel("Email").fill(email);
    await page.getByLabel("Password").fill(password);
    await page.getByRole("button", { name: "Accedi" }).click();
    await expect(page.getByText("Verifica in due passaggi")).toBeVisible();
    expect(await page.evaluate(() => sessionStorage.getItem("alveo_token"))).toBeNull();
    await page.getByLabel("Codice di verifica").fill("12345678");
    await page.getByRole("button", { name: "Verifica ed entra" }).click();
    await expect(page.getByRole("alert")).toContainText("codice non valido");
    await page.getByLabel("Codice di verifica").fill(recovery[0]);
    await page.getByRole("button", { name: "Verifica ed entra" }).click();
    await expect(page.getByRole("link", { name: "Console admin" })).toBeVisible();
    // A recovery code works once.
    const again = await page.request.post("/api/v1/auth/login", { data: { email, password } });
    const mfa = (await again.json()).mfa_token;
    expect((await page.request.post("/api/v1/auth/login/mfa", { data: { token: mfa, code: recovery[0] } })).status()).toBe(422);
  });

  await test.step("token API e webhook", async () => {
    await open(page, "/admin/integrazioni");
    await page.getByRole("button", { name: "Nuovo token" }).click();
    await page.locator("label", { hasText: /^Nome/ }).locator("input").fill(`Monitoraggio ${tag}`);
    await page.getByRole("button", { name: "Salva" }).click();
    const token = await page.getByLabel(`Token «Monitoraggio ${tag}»`).inputValue();
    expect(token).toMatch(/^alv_[0-9a-f]{48}$/);
    const r = await page.request.post("/api/v1/tickets", {
      headers: { Authorization: `Bearer ${token}` },
      data: { type: "incident", title: `Allarme dal monitoraggio ${tag}`, description: "Disco pieno", requester: "Lucia Verdi" },
    });
    expect(r.status()).toBe(201);
    expect((await r.json()).requester).toBe("Lucia Verdi");
    // A token cannot make other tokens.
    expect((await page.request.get("/api/v1/admin/api-tokens", { headers: { Authorization: `Bearer ${token}` } })).status()).toBe(403);
    await page.getByRole("button", { name: "Chiudi" }).click();
    await page.getByRole("button", { name: `Revoca Monitoraggio ${tag}` }).click();
    await expect(page.getByText("Token revocato")).toBeVisible();
    expect((await page.request.get("/api/v1/tickets", { headers: { Authorization: `Bearer ${token}` } })).status()).toBe(401);

    await page.getByRole("button", { name: "Nuovo webhook" }).click();
    await page.locator("label", { hasText: /^Nome/ }).locator("input").fill(`Canale ${tag}`);
    await page.locator("label", { hasText: "Indirizzo" }).locator("input").fill("https://hooks.example.org/alveo");
    for (const ev of ["Ticket aperto", "Cambio di fase", "Assegnazione", "Nuovo messaggio", "SLA a rischio"]) await page.getByRole("button", { name: ev, exact: true }).click();
    await page.getByRole("button", { name: "Salva" }).click();
    await expect(page.getByLabel("Segreto per verificare la firma")).toHaveValue(/^whsec_/);
    await expect(page.locator("li", { hasText: `Canale ${tag}` })).toContainText("SLA scaduto");
  });

  await test.step("conservazione dei dati e diritto all'oblio", async () => {
    await open(page, "/admin/privacy");
    await page.getByLabel("Conserva il registro delle email").selectOption("365");
    await page.getByRole("button", { name: "Salva modifiche" }).click();
    await expect.poll(async () => (await api(page, "GET", "/admin/settings")).body.retention?.mailLog).toBe(365);

    const gone = `Bruno Gialli ${tag}`;
    await api(page, "POST", "/admin/people", { name: gone, email: `bruno.${tag}@example.org`, role: "requester", active: true, skills: [] });
    const own = (await api(page, "POST", "/tickets", { type: "request", title: `Badge nuovo ${tag}`, description: `Per ${gone}`, requester: gone })).body;
    await open(page, "/admin/persone");
    const download = page.waitForEvent("download");
    await page.getByRole("button", { name: `Scarica i dati di ${gone}` }).click();
    expect((await download).suggestedFilename()).toMatch(/\.json$/);
    await page.getByRole("button", { name: `Cancella ${gone}` }).click();
    await page.getByLabel("Conferma il nome").fill(gone);
    await page.getByRole("button", { name: "Cancella definitivamente" }).click();
    await expect(page.getByText("Persona rimossa").first()).toBeVisible();
    await expect(page.locator("main").getByText(gone)).toHaveCount(0);
    const after = (await api(page, "GET", `/tickets/${own.id}`)).body;
    expect(after.requester).toMatch(/^Persona rimossa /);
    expect(after.description).not.toContain(gone);
  });

  errors.check();
});
