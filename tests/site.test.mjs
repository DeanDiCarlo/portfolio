import assert from "node:assert/strict";
import { test } from "node:test";
import { siteOrigin } from "../lib/site.ts";

test("origin is disabled until explicitly configured", () => {
  assert.equal(siteOrigin(undefined, "production"), null);
  assert.equal(siteOrigin("", undefined), null);
});

test("accepts and normalizes a canonical custom origin", () => {
  assert.equal(siteOrigin("https://portfolio.example/", "production"), "https://portfolio.example");
  assert.equal(siteOrigin("https://portfolio.example", undefined), "https://portfolio.example");
});

test("only the approved Vercel hostname can advertise production pages", () => {
  const approved = "https://deandicarlo.vercel.app";
  assert.equal(siteOrigin(approved, "production"), approved);
  assert.equal(siteOrigin(`${approved}/`, undefined), approved);
  for (const env of ["preview", "development"]) assert.equal(siteOrigin(approved, env), null);
  for (const value of ["https://portfolio-pink-seven-28.vercel.app", "https://deandicarlo-git-main.vercel.app", "https://pr.deandicarlo.vercel.app", `${approved}/about`]) {
    assert.throws(() => siteOrigin(value, "production"), /SITE_ORIGIN/);
  }
});

test("preview and development remain noindex even with an origin", () => {
  assert.equal(siteOrigin("https://portfolio.example", "preview"), null);
  assert.equal(siteOrigin("https://portfolio.example", "development"), null);
  assert.equal(siteOrigin("not a URL", "preview"), null);
});

test("rejects insecure, noncanonical, preview and malformed origins without exposing the input", () => {
  for (const value of [
    "http://portfolio.example", "https://account:password@portfolio.example",
    "https://portfolio.example/path", "https://portfolio.example?key=value", "https://portfolio.example#hash",
    "https://portfolio.example:8000", "https://portfolio.example:443", "https://portfolio.vercel.app",
    "https://portfolio.vercel.app.", "https://portfolio.localhost", "https://localhost", "https://127.0.0.1",
    "https://bad..example", "https://-bad.example", "https://bad_host.example",
    "portfolio.example", "not a URL",
  ]) {
    assert.throws(() => siteOrigin(value, "production"), {
      message: "SITE_ORIGIN must be a canonical HTTPS origin without a path or a preview hostname",
    });
  }
});
