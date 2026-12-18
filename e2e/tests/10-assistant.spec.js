// The assistant beyond the suggestion: similar tickets, writing tools and
// the MCP server for AI clients.
const { test, expect } = require("@playwright/test");
const { signIn, open, api, watchErrors } = require("./helpers");

const tag = Date.now().toString(36);

test("ticket simili, strumenti di scrittura e server MCP", async ({ page }) => {
  const errors = watchErrors(page, /40[134]|422/);
  await signIn(page, "agent");
  const a = (await api(page, "POST", "/tickets", { type: "incident", title: `Plotter ${tag} inceppato al terzo piano`, description: "Carta bloccata nel plotter", requester: "Anna Rossi" })).body;
  const b = (await api(page, "POST", "/tickets", { type: "incident", title: `Il plotter ${tag} si inceppa`, description: "Il plotter blocca la carta", requester: "Anna Rossi" })).body;

  await test.step("i ticket simili sul ticket", async () => {
    await open(page, `/ticket/${a.id}`);
    await expect(page.getByRole("list", { name: "Ticket simili" })).toContainText(b.key);
    await expect(page.getByText("Per parole in comune")).toBeVisible();
  });

  await test.step("gli strumenti di scrittura dicono cosa manca senza provider", async () => {
    await page.getByLabel("Risposta", { exact: true }).fill("ciao anna, guardo il plotter");
    await page.getByRole("button", { name: "Scrivi con l'AI" }).click();
    await page.getByRole("menuitem", { name: "Migliora il testo" }).click();
    await expect(page.getByText("l'assistente AI non è configurato")).toBeVisible();
    await expect(page.getByLabel("Risposta", { exact: true })).toHaveValue("ciao anna, guardo il plotter");
  });

  await test.step("un client MCP lavora con un token", async () => {
    await signIn(page, "admin");
    const token = (await api(page, "POST", "/admin/api-tokens", { name: `Agente ${tag}`, role: "agent", days: 30 })).body.token;
    const call = (method, params) =>
      page.request.post("/api/v1/mcp", {
        headers: { Authorization: `Bearer ${token}`, "MCP-Protocol-Version": "2026-07-28", "Mcp-Method": method, Accept: "application/json, text/event-stream" },
        data: { jsonrpc: "2.0", id: 1, method, params: { ...params, _meta: { "io.modelcontextprotocol/protocolVersion": "2026-07-28" } } },
      });
    const discover = await (await call("server/discover", {})).json();
    expect(discover.result.supportedVersions).toContain("2026-07-28");
    const tools = await (await call("tools/list", {})).json();
    expect(tools.result.tools.map((t) => t.name)).toEqual(["search_tickets", "get_ticket", "similar_tickets", "search_knowledge", "create_ticket", "add_comment", "update_ticket"]);
    const found = await (await call("tools/call", { name: "similar_tickets", arguments: { key: a.key } })).json();
    expect(found.result.isError).toBe(false);
    expect(found.result.structuredContent.items.map((x) => x.key)).toContain(b.key);
    const note = await (await call("tools/call", { name: "add_comment", arguments: { key: b.key, body: `Duplicato di ${a.key}` } })).json();
    expect(note.result.isError).toBe(false);
    await open(page, `/ticket/${b.id}`);
    await expect(page.getByText(`Duplicato di ${a.key}`)).toBeVisible();
    await expect(page.getByText(`API · Agente ${tag}`).first()).toBeVisible();
  });

  errors.check();
});
