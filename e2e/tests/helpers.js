const { expect } = require("@playwright/test");

// signIn opens the app as a demo account of the given role (admin, agent or requester).
async function signIn(page, role) {
  await page.goto("/");
  await page.evaluate(async (role) => {
    const r = await fetch("/api/v1/auth/demo", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ role }) });
    if (!r.ok) throw new Error("demo sign-in failed: " + r.status);
    const j = await r.json();
    sessionStorage.setItem("alveo_token", j.access_token);
    sessionStorage.setItem("alveo_token_expires_at", String(Date.now() + j.expires_in * 1000));
  }, role);
  await page.reload();
}

// open navigates to an in-app hash route and reloads, so the app reads it fresh.
async function open(page, hash) {
  await page.goto("/#" + hash);
  await page.reload();
}

// api calls the REST API with the page's session token.
function api(page, method, path, body) {
  return page.evaluate(
    async ([method, path, body]) => {
      const r = await fetch("/api/v1" + path, {
        method,
        headers: { "Content-Type": "application/json", Authorization: "Bearer " + sessionStorage.getItem("alveo_token") },
        body: body ? JSON.stringify(body) : undefined,
      });
      return { status: r.status, body: await r.json().catch(() => null) };
    },
    [method, path, body],
  );
}

// watchErrors collects page errors and console errors, except the HTTP
// errors listed in allowed, which the tests cause on purpose.
function watchErrors(page, allowed = /$^/) {
  const errs = [];
  page.on("pageerror", (e) => errs.push(e.message));
  page.on("console", (m) => m.type() === "error" && !allowed.test(m.text()) && errs.push(m.text()));
  return { check: () => expect(errs, "errori in console").toEqual([]) };
}

// walk applies ticket updates in order through the API, each one must pass.
async function walk(page, id, steps) {
  for (const body of steps) {
    const r = await api(page, "PATCH", "/tickets/" + id, body);
    expect(r.status, JSON.stringify(body) + " " + JSON.stringify(r.body)).toBe(200);
  }
}

async function noHorizontalScroll(page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
}

module.exports = { signIn, open, api, walk, watchErrors, noHorizontalScroll };
