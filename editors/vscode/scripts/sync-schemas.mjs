// Copies lib/schema/*.schema.json into ./schemas. With --check it only reports drift (exit 1).
import { readdirSync, readFileSync, writeFileSync, mkdirSync, existsSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const src = join(here, "..", "..", "..", "lib", "schema");
const dst = join(here, "..", "schemas");
const check = process.argv.includes("--check");
if (!check) mkdirSync(dst, { recursive: true });
let drift = 0;
for (const f of readdirSync(src).filter((n) => n.endsWith(".schema.json"))) {
  const want = readFileSync(join(src, f));
  const have = existsSync(join(dst, f)) ? readFileSync(join(dst, f)) : null;
  if (have && have.equals(want)) continue;
  drift++;
  if (!check) writeFileSync(join(dst, f), want);
}
if (check && drift) {
  console.error(`${drift} schema file(s) differ from lib/schema: run npm run sync-schemas`);
  process.exit(1);
}
