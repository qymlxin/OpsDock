import { execSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

const target = path.resolve("src/schema.d.ts");
const tmp = path.resolve(".schema.check.d.ts");
execSync(`npx openapi-typescript ../../api/openapi.yaml -o "${tmp}"`, { stdio: "inherit" });

const expected = fs.readFileSync(tmp, "utf8");
fs.unlinkSync(tmp);
if (!fs.existsSync(target) || fs.readFileSync(target, "utf8") !== expected) {
  console.error("SDK drift detected! Run `pnpm sdk:generate`.");
  process.exit(1);
}
console.log("SDK schema.d.ts matches api/openapi.yaml (zero drift).");
