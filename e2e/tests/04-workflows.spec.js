// The ITIL workflows of each ticket type, in the ITIL base and swarming models.
const { test, expect } = require("@playwright/test");
const { signIn, open, api, watchErrors, noHorizontalScroll } = require("./helpers");

async function setMode(page, mode) {
  const s = (await api(page, "GET", "/admin/settings")).body;
  expect((await api(page, "PUT", "/admin/settings", { ...s, workflow: mode })).status).toBe(200);
}

const current = (page) => page.locator("[aria-current=step]");

test("workflow ITIL e Swarming", async ({ page }) => {
  const errors = watchErrors(page, /422/);
  await signIn(page, "admin");
  await setMode(page, "itil");
  const inc = (await api(page, "POST", "/tickets", { type: "incident", title: "Workflow: server di stampa giù", requester: "Anna Rossi", priority: 2 })).body;

  await test.step("ITIL: escalation dal primo al secondo livello", async () => {
    await open(page, "/ticket/" + inc.id);
    await expect(current(page)).toHaveText("Registrato");
    await page.getByRole("button", { name: "Primo livello" }).click();
    await expect(current(page)).toHaveText("Primo livello");
    await page.getByRole("button", { name: "Secondo livello" }).click();
    await expect(current(page)).toHaveText("Secondo livello");
    await expect(page.locator("main li", { hasText: "Fase: Secondo livello" })).toHaveCount(1);
  });

  await test.step("il server rifiuta i passaggi non previsti", async () => {
    const r = await api(page, "PATCH", "/tickets/" + inc.id, { stage: "closed" });
    expect(r.status).toBe(422);
    expect(r.body.error).toContain("non consente");
  });

  await test.step("la console admin passa al modello Swarming", async () => {
    await open(page, "/admin/workflow");
    await page.getByRole("radio", { name: /Swarming/ }).click();
    await expect(page.getByText("Nello sciame").first()).toBeVisible();
    await page.getByRole("button", { name: "Salva modifiche" }).click();
    await expect.poll(async () => (await api(page, "GET", "/workflows")).body.mode).toBe("swarming");
  });

  await test.step("Swarming: niente livelli, sciame con owner ed esperti", async () => {
    await open(page, "/ticket/" + inc.id);
    await expect(current(page)).toHaveText("Nello sciame");
    await expect(page.getByLabel("Fasi del workflow").getByText("Secondo livello")).toHaveCount(0);
    const members = page.getByLabel("Membri dello sciame").locator("li[data-member]");
    await page.getByRole("button", { name: /Unisciti allo sciame/ }).click();
    await expect(members).toHaveCount(1);
    await page.getByLabel("Coinvolgi un esperto").selectOption({ index: 1 });
    await expect(members).toHaveCount(2);
    await page.getByRole("button", { name: /Guida tu/ }).click();
    await expect(page.getByText("Owner", { exact: true })).toBeVisible();
    await expect(members).toHaveCount(2);

    const inc2 = (await api(page, "POST", "/tickets", { type: "incident", title: "Workflow: VPN lenta" })).body;
    await open(page, "/ticket/" + inc2.id);
    await page.getByRole("button", { name: "Nello sciame" }).click();
    await expect(page.getByText("Owner", { exact: true })).toBeVisible();
  });

  await test.step("change: valutazione, approvazione e pianificazione", async () => {
    await open(page, "/nuovo");
    await page.getByRole("button", { name: /Change/ }).click();
    await page.getByPlaceholder("Es. La VPN non si connette").fill("Workflow: aggiornamento switch");
    await page.getByRole("button", { name: "Crea ticket" }).click();
    await expect(page.locator("main h1")).toContainText("switch");
    await expect(page.getByText(/^CHG-\d+$/)).toBeVisible();
    for (const s of ["Valutazione", "In approvazione", "Pianificato"]) {
      await page.getByRole("button", { name: s }).first().click();
      await expect(current(page)).toHaveText(s);
    }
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

  await test.step("la lista filtra per tipo", async () => {
    await open(page, "/ticket?f=all&t=change");
    const rows = page.locator("main ul li");
    await expect(rows.first()).toBeVisible();
    for (const r of await rows.allInnerTexts()) expect(r).toContain("CHG-");
  });

  await test.step("mobile", async () => {
    await page.setViewportSize({ width: 390, height: 844 });
    await open(page, "/ticket/" + inc.id);
    await expect(current(page)).toBeVisible();
    await noHorizontalScroll(page);
  });

  await setMode(page, "itil");
  errors.check();
});
