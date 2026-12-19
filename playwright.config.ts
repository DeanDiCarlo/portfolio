import { defineConfig } from "@playwright/test";

const baseURL = "http://127.0.0.1:3177";

export default defineConfig({
  testDir: "./tests",
  testMatch: "production.spec.ts",
  workers: 1,
  use: { baseURL, reducedMotion: "reduce", serviceWorkers: "block" },
  webServer: {
    command: "npm start -- -H 127.0.0.1 -p 3177",
    url: baseURL,
    reuseExistingServer: false,
  },
});
