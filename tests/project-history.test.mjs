import assert from "node:assert/strict";
import test from "node:test";
import { apiPort, differsFromSnapshot, historyURL, isJSON, parseHistory } from "../lib/project-history.ts";

const slug = "finsight";
const revision = (n) => n.toString(16).padStart(40, "0");
const entry = (overrides = {}) => ({
  sourceRevision: revision(2), importedAt: "2026-12-17T16:18:45.11324Z", stage: "Completed Study",
  scopeVersion: 2, completion: 100, frozen: false, ...overrides,
});
const available = (history) => ({ slug, status: "available", history });
const unavailable = { slug, status: "unavailable", history: null };

test("available empty and unavailable are valid, distinct results", () => {
  assert.deepEqual(parseHistory(available([]), slug), available([]));
  assert.deepEqual(parseHistory(unavailable, slug), unavailable);
  assert.equal(parseHistory(null, slug), null);
});

test("rejects the wrong slug, status shape, and unexpected fields", () => {
  for (const response of [
    { ...available([]), slug: "teach" },
    { ...unavailable, status: "ready" },
    available(null),
    { ...unavailable, history: [] },
    { ...available([]), extra: "not projected" },
    available([entry({ extra: "not projected" })]),
  ]) assert.equal(parseHistory(response, slug), null);
  assert.equal(parseHistory({ ...unavailable, slug: "../history" }, "../history"), null);
});

test("preserves unknown scope and completion, zero, and older scope versions", () => {
  const rows = [
    entry({ completion: 0 }),
    entry({ sourceRevision: revision(1), scopeVersion: 1, completion: null }),
    entry({ sourceRevision: revision(0), importedAt: "2025-01-01T00:00:00Z", scopeVersion: null, completion: null }),
  ];
  assert.deepEqual(parseHistory(available(rows), slug), available(rows));
});

test("rejects invalid scope versions, completion, stage, and frozen flag", () => {
  for (const overrides of [
    { scopeVersion: 0 }, { scopeVersion: -1 }, { scopeVersion: 1.5 }, { scopeVersion: "2" },
    { scopeVersion: 2_147_483_648 }, { scopeVersion: null, completion: 0 },
    { completion: 101 }, { completion: -1 }, { completion: 1.5 }, { stage: "Released" }, { frozen: "false" },
  ]) assert.equal(parseHistory(available([entry(overrides)]), slug), null);
});

test("rejects malformed revisions and timestamps that are not Go UTC imports", () => {
  for (const sourceRevision of ["a".repeat(39), "A".repeat(40), "z".repeat(40), "a".repeat(40) + "\n"]) {
    assert.equal(parseHistory(available([entry({ sourceRevision })]), slug), null);
  }
  for (const importedAt of [
    "not a timestamp", "2025-02-29T16:18:45Z", "2026-12-17T16:18Z",
    "2026-12-17T16:18:45+00:00", "2026-12-17T16:18:45.1234567891Z",
  ]) assert.equal(parseHistory(available([entry({ importedAt })]), slug), null);
});

test("rejects duplicate revisions and more than 50 entries", () => {
  const duplicate = [entry(), entry({ importedAt: "2026-12-16T16:18:45Z" })];
  assert.equal(parseHistory(available(duplicate), slug), null);
  const rows = Array.from({ length: 51 }, (_, i) => entry({ sourceRevision: revision(50 - i) }));
  assert.deepEqual(parseHistory(available(rows.slice(1)), slug), available(rows.slice(1)));
  assert.equal(parseHistory(available(rows), slug), null);
});

test("requires descending import time and descending revision on equal times", () => {
  const earlier = entry({ sourceRevision: revision(3), importedAt: "2026-12-16T16:18:45Z" });
  const later = entry();
  const tied = entry({ sourceRevision: revision(1), importedAt: "2026-12-17T16:18:45.113240Z" });
  assert.deepEqual(parseHistory(available([later, tied, earlier]), slug), available([later, tied, earlier]));
  for (const rows of [[earlier, later], [tied, later]]) assert.equal(parseHistory(available(rows), slug), null);
});

test("orders same-second imports with nanosecond precision", () => {
  const rows = [".9", ".100000001", ".1", ".099999999", ""].map((fraction, i) => entry({
    sourceRevision: revision(i), importedAt: `2026-12-17T16:18:45${fraction}Z`,
  }));
  assert.deepEqual(parseHistory(available(rows), slug), available(rows));
  assert.equal(parseHistory(available([rows[2], rows[1]]), slug), null);
});

test("compares the latest projection to the snapshot without discarding it", () => {
  const latest = entry();
  const current = { stage: "Completed Study", scopeVersion: 2, completion: 100, frozen: false };
  assert.equal(differsFromSnapshot(latest, current), false);
  for (const changed of [{ scopeVersion: 3 }, { stage: "Discovery" }, { completion: null }, { frozen: true }]) {
    assert.equal(differsFromSnapshot(latest, { ...current, ...changed }), true);
    assert.deepEqual(parseHistory(available([latest]), slug), available([latest]));
  }
});

test("accepts only decimal loopback port numbers in range", () => {
  assert.equal(apiPort("80"), 80);
  assert.equal(apiPort("8081"), 8081);
  assert.equal(apiPort("65535"), 65535);
  for (const value of [undefined, "", "0", "65536", "-1", "+80", "1.0", "1e3", "8081\n", " 8081", "http://127.0.0.1:8081"]) {
    assert.equal(apiPort(value), null);
  }
});

test("rejects ports blocked by Node Fetch", () => {
  for (const value of ["1", "6000", "06000", "6667", "10080"]) assert.equal(apiPort(value), null);
  assert.equal(apiPort("6001"), 6001);
});

test("prefers the service binding and preserves its path prefix", () => {
  for (const binding of ["https://go.example/private", "https://go.example/private/"]) {
    assert.equal(historyURL(slug, binding, "8081")?.href, "https://go.example/private/api/v1/projects/finsight/history");
  }
});

test("fails closed on invalid service bindings without falling back to loopback", () => {
  for (const binding of ["", "not a URL", "ftp://go.example", "http://user:pass@go.example", "http://go.example?key=value", "http://go.example/#fragment"]) {
    assert.equal(historyURL(slug, binding, "8081"), null);
  }
});

test("uses a valid loopback port only without a service binding", () => {
  assert.equal(historyURL(slug, undefined, "8081")?.href, "http://127.0.0.1:8081/api/v1/projects/finsight/history");
  assert.equal(historyURL(slug, undefined, "6000"), null);
  assert.equal(historyURL(slug, undefined, undefined), null);
  assert.equal(historyURL("../other", "https://go.example", "8081"), null);
});

test("requires the application/json media type", () => {
  const response = (type) => new Response(null, { headers: { "Content-Type": type } });
  assert.equal(isJSON(response("application/json")), true);
  assert.equal(isJSON(response("Application/JSON; charset=utf-8")), true);
  for (const type of ["text/html", "application/jsonp", "application/problem+json"]) {
    assert.equal(isJSON(response(type)), false);
  }
  assert.equal(isJSON(new Response(null)), false);
});
