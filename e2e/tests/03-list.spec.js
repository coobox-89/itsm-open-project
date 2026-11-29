// The ticket list on larger volumes: server paging, search, order and saved views.
const { test, expect } = require("@playwright/test");
const { signIn, open, watchErrors, noHorizontalScroll } = require("./helpers");

test("lista: paginazione, ricerca, ordinamento e viste salvate", async ({ page }) => {
  const errors = watchErrors(page);
  await signIn(page, "agent");
  const tag = "z" + Date.now().toString(36);
  await page.evaluate(async (tag) => {
    const h = { "Content-Type": "application/json", Authorization: "Bearer " + sessionStorage.getItem("alveo_token") };
    for (let i = 0; i < 40; i++) {
      await fetch("/api/v1/tickets", {
        method: "POST",
        headers: h,
        body: JSON.stringify({ type: "incident", title: `Carico lista ${tag} ${i}${i % 2 ? " attività" : ""}`, requester: "Prova Carico", priority: 1 + (i % 4) }),
      });
    }
  }, tag);

  const footer = page.getByText(/^\d+–\d+ di \d+$/);
  await test.step("pagine da 25 e indirizzo condivisibile", async () => {
    await open(page, "/ticket?f=all");
    await expect(footer).toHaveText(/^1–25 di \d+$/);
    expect(Number((await footer.innerText()).split("di ")[1])).toBeGreaterThanOrEqual(40);
    await expect(page.locator("main ul li")).toHaveCount(25);
    await page.getByRole("button", { name: /Successivi/ }).click();
    await expect(footer).toHaveText(/^26–50 di/);
    await expect(page).toHaveURL(/p=2/);
    await page.reload();
    await expect(footer).toHaveText(/^26–50 di/);
  });

  await test.step("ricerca senza accenti e ordinamento per priorità", async () => {
    await page.getByLabel("Cerca nei ticket").fill("carico attivita " + tag);
    await expect(footer).toHaveText("1–20 di 20");
    await expect(page.locator("main ul")).toContainText("attività");
    await page.getByLabel("Ordina").selectOption("priority");
    // The matches are P2 and P4, so the first page starts with P2.
    await expect(page.locator("main ul li").first()).toContainText("P2");
  });

  await test.step("vista salvata, riaperta ed eliminata", async () => {
    await page.getByRole("button", { name: /Salva questa vista/ }).click();
    await page.getByLabel("Nome della vista").fill("Carico urgente");
    await page.keyboard.press("Enter");
    const chip = page.locator('button[title="Apri la vista \\"Carico urgente\\""]');
    await expect(chip).toBeVisible();
    await open(page, "/ticket");
    await chip.click();
    await expect(footer).toHaveText("1–20 di 20");
    await expect(page.getByLabel("Cerca nei ticket")).toHaveValue("carico attivita " + tag);
    await expect(page.getByLabel("Ordina")).toHaveValue("priority");
    await page.getByRole("button", { name: "Elimina la vista Carico urgente" }).click();
    await expect(chip).toHaveCount(0);
  });

  await test.step("conteggi sulle viste e mobile", async () => {
    await page.getByRole("button", { name: /^Scaduti/ }).click();
    await expect(page.locator("main")).not.toContainText("…");
    await page.setViewportSize({ width: 390, height: 844 });
    await open(page, "/ticket?f=all");
    await expect(footer).toHaveText(/^1–25 di/);
    await noHorizontalScroll(page);
  });
  errors.check();
});
