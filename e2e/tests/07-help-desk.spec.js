// The help desk tools: customer companies, files, tags, links and merging,
// canned responses, macros, signatures and the incoming email settings.
const { test, expect } = require("@playwright/test");
const { signIn, open, api, watchErrors } = require("./helpers");

const tag = Date.now().toString(36);

test("aziende clienti, tag, file, risposte pronte, macro e unione", async ({ page }) => {
  const errors = watchErrors(page, /401|404|422/);
  await signIn(page, "admin");
  const company = `Rossi ${tag} Srl`;
  const domain = `rossi${tag}.it`;

  await test.step("un'azienda cliente con il suo dominio", async () => {
    await open(page, "/admin/aziende");
    await page.getByRole("button", { name: "Aggiungi azienda" }).click();
    await page.locator("label", { hasText: "Ragione sociale" }).locator("input").fill(company);
    await page.locator("label", { hasText: "Domini email" }).locator("input").fill(domain);
    await page.getByRole("button", { name: "Salva" }).click();
    await expect(page.locator("li", { hasText: company })).toContainText("@" + domain);
  });

  await test.step("risposta pronta, macro e firma dalla console", async () => {
    await open(page, "/admin/risposte");
    await page.getByRole("button", { name: "Nuova risposta" }).click();
    await page.locator("label", { hasText: /^Nome/ }).locator("input").fill(`Saluto ${tag}`);
    await page.locator("label", { hasText: "Parola rapida" }).locator("input").fill(`ciao${tag}`);
    await page.locator("label", { hasText: /^Testo/ }).locator("textarea").fill("Buongiorno {{requester.name}}, ci pensiamo noi per {{ticket.key}}.");
    await page.getByRole("button", { name: "Salva" }).click();
    await expect(page.getByText(`::ciao${tag}`)).toBeVisible();

    await page.getByRole("button", { name: "Nuova macro" }).click();
    await page.locator("label", { hasText: /^Nome/ }).locator("input").fill(`Presa in carico ${tag}`);
    await page.locator("label", { hasText: "Priorità" }).locator("select").selectOption("2");
    await page.locator("label", { hasText: "Assegna a" }).locator("select").selectOption("me");
    await page.locator("label", { hasText: "Aggiunge i tag" }).locator("input").fill(`macro${tag}`);
    await page.locator("label", { hasText: "Nota interna" }).locator("textarea").fill("Preso in carico da {{agent.name}}");
    await page.getByRole("button", { name: "Salva" }).click();
    await expect(page.locator("li", { hasText: `Presa in carico ${tag}` })).toContainText("assegna a me");
  });

  // A ticket from someone at the company takes the company by the domain.
  const a = (await api(page, "POST", "/tickets", { type: "incident", title: `Stampante ferma ${tag}`, description: "Secondo piano", requester: `mario@${domain}` })).body;
  const b = (await api(page, "POST", "/tickets", { type: "incident", title: `Stampante non stampa ${tag}`, description: "Doppione", requester: `mario@${domain}` })).body;
  expect(a.organization).toBe(company);

  await test.step("la lista filtra per azienda", async () => {
    await open(page, `/ticket?f=all&org=${encodeURIComponent(company)}`);
    await expect(page.getByRole("button", { name: `Togli il filtro ${company}` })).toBeVisible();
    await expect(page.locator("main li a", { hasText: tag })).toHaveCount(2);
  });

  await test.step("tag, file e risposta pronta sul ticket", async () => {
    await open(page, `/ticket/${a.id}`);
    await page.getByLabel("Nuovo tag").fill(`stampa${tag}`);
    await page.getByLabel("Nuovo tag").press("Enter");
    await expect(page.getByText("Tag aggiornati")).toBeVisible();

    await page.getByLabel("Risposta", { exact: true }).fill(`::ciao${tag} `);
    await expect(page.getByLabel("Risposta", { exact: true })).toHaveValue(new RegExp(`ci pensiamo noi per ${a.key}`));
    await page.getByLabel("Scegli file da allegare").setInputFiles({ name: "errore.txt", mimeType: "text/plain", buffer: Buffer.from("codice E42") });
    await expect(page.locator("[data-file='errore.txt']")).toBeVisible();
    await page.getByRole("button", { name: "Invia risposta" }).click();
    await expect(page.getByText("Risposta inviata al richiedente")).toBeVisible();
    const t = (await api(page, "GET", `/tickets/${a.id}`)).body;
    const last = t.comments[t.comments.length - 1];
    expect(last.body).toContain(`ci pensiamo noi per ${a.key}`);
    expect(last.attachments.map((f) => f.name)).toEqual(["errore.txt"]);
    expect(t.tags).toContain(`stampa${tag}`);
  });

  await test.step("la macro cambia più cose con un clic", async () => {
    await page.getByRole("button", { name: "Macro" }).click();
    await page.getByRole("button", { name: new RegExp(`Presa in carico ${tag}`) }).click();
    await expect(page.getByText(`Macro "Presa in carico ${tag}" applicata`)).toBeVisible();
    const t = (await api(page, "GET", `/tickets/${a.id}`)).body;
    expect(t.priority).toBe(2);
    expect(t.tags).toContain(`macro${tag}`);
    expect(t.comments.some((c) => c.kind === "note" && c.body.startsWith("Preso in carico da"))).toBe(true);
  });

  await test.step("il doppione si unisce e rimanda all'originale", async () => {
    await open(page, `/ticket/${b.id}`);
    await page.getByRole("button", { name: "Unisci a un altro ticket" }).click();
    await page.getByLabel("Ticket in cui unire").fill(a.key);
    await page.getByRole("button", { name: "Unisci", exact: true }).click();
    // The page moves to the ticket that stays, which now has the duplicate's messages.
    await expect(page.getByRole("heading", { name: `Stampante ferma ${tag}` })).toBeVisible();
    await expect(page.getByText("Doppione").first()).toBeVisible();
    await open(page, `/ticket/${b.id}`);
    await expect(page.getByText(`Unito a ${a.key}`).first()).toBeVisible();
    await page.getByRole("link", { name: a.key, exact: true }).click();
    await expect(page.getByRole("heading", { name: `Stampante ferma ${tag}` })).toBeVisible();
  });

  await test.step("la posta in arrivo si configura dalla console", async () => {
    await open(page, "/admin/arrivo");
    await expect(page.getByRole("heading", { name: "Posta in arrivo" })).toBeVisible();
    await page.getByRole("button", { name: "Nuovo filtro" }).click();
    await page.locator("label", { hasText: /^Nome/ }).locator("input").fill(`Newsletter ${tag}`);
    await page.locator("label", { hasText: /^Valore/ }).locator("input").fill("newsletter");
    await page.getByRole("switch").first().click();
    await page.getByRole("button", { name: "Salva" }).click();
    await expect(page.locator("li", { hasText: `Newsletter ${tag}` })).toContainText("ignora");
  });
  errors.check();
});

test("il richiedente non vede tag, note né collegamenti", async ({ page }) => {
  await signIn(page, "requester");
  const t = (await api(page, "POST", "/tickets", { type: "incident", title: `Portatile lento ${tag}`, description: "Da ieri", requester: "", tags: ["segreto"] })).body;
  expect(t.tags ?? []).toEqual([]);
  await open(page, `/ticket/${t.id}`);
  await page.getByLabel("Scegli file da allegare").setInputFiles({ name: "schermata.png", mimeType: "image/png", buffer: Buffer.from("89504e470d0a1a0a", "hex") });
  await expect(page.locator("[data-file='schermata.png']")).toBeVisible();
  await page.getByRole("button", { name: "Invia" }).click();
  await expect(page.getByText("Messaggio inviato")).toBeVisible();
  await expect(page.getByRole("button", { name: "Macro" })).toHaveCount(0);
  await expect(page.getByText("Ticket collegati")).toHaveCount(0);
});
