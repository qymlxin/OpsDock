import fs from "node:fs";
import path from "node:path";

const forbidden = [
  "modernc.org",
  "pgx",
  "k8s.io",
  "@kubernetes/client-node",
  "better-sqlite3",
  "pg",
];

function walk(dir, out = []) {
  if (!fs.existsSync(dir)) return out;
  for (const ent of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, ent.name);
    if (ent.isDirectory() && ent.name !== "node_modules" && ent.name !== "dist") {
      walk(p, out);
    } else if (/\.(ts|tsx|js|jsx|mjs)$/.test(ent.name)) {
      out.push(p);
    }
  }
  return out;
}

const files = [
  ...walk("packages/sdk/src"),
  ...walk("packages/client-core/src"),
  ...walk("packages/ui/src"),
  ...walk("apps/web/src"),
  ...walk("apps/mobile/src"),
];

let failed = false;
for (const f of files) {
  const src = fs.readFileSync(f, "utf8");
  for (const bad of forbidden) {
    const re = new RegExp(`from\\s+["']${bad}(?:[/"'])`);
    if (re.test(src)) {
      console.error(`Boundary violation: ${f} imports forbidden package "${bad}"`);
      failed = true;
    }
  }
}

if (failed) process.exit(1);
console.log(`Frontend boundary check PASS (${files.length} files scanned).`);
