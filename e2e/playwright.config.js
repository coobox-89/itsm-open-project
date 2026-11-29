// End-to-end tests against a running server with the demo data.
// Start it with ITSM_DEV_AUTH=true and ITSM_SEED_DEMO=true on a fresh database,
// then run: npm test (E2E_BASE_URL defaults to http://localhost:8090).
const { defineConfig, devices } = require("@playwright/test");

module.exports = defineConfig({
  testDir: "./tests",
  // The specs share one database and change it, so they run one at a time, in file order.
  workers: 1,
  fullyParallel: false,
  timeout: 120_000,
  expect: { timeout: 8_000 },
  retries: 0,
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : "list",
  use: {
    baseURL: process.env.E2E_BASE_URL || "http://localhost:8090",
    trace: "off",
    screenshot: "only-on-failure",
    ...devices["Desktop Chrome"],
    viewport: { width: 1440, height: 900 },
  },
});
