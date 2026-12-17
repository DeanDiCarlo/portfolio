import { spawnSync } from "node:child_process";
import { mkdirSync, writeFileSync } from "node:fs";
import { getObservatoryManifest } from "../lib/projects.ts";

const output = spawnSync("go", ["run", "./cmd/observatory"], {
  cwd: "go",
  input: JSON.stringify(getObservatoryManifest()),
  encoding: "utf8",
  stdio: ["pipe", "pipe", "inherit"],
});

if (output.error) throw output.error;
if (output.status !== 0) process.exit(output.status ?? 1);

mkdirSync("generated", { recursive: true });
writeFileSync("generated/observatory.json", output.stdout);
