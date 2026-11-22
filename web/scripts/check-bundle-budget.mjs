// scripts/check-bundle-budget.mjs — the bundle budget from docs/rewrite-plan.md §9 used to be a number written in
// prose and re-measured by hand after every deploy; it is now a real check that fails. Hand-tracking drifted: three
// separate slices ended with "149.5 kB, 220 bytes of headroom" notes and nothing stopped the next one from landing
// over the line without anyone noticing until it was already shipped.
//
// Measures the *gzip* size of every built JS chunk under internal/web/static/next/assets — what actually crosses
// the wire — not the on-disk size, which is ~3.3× larger and says nothing useful about load time.
//
// Raised from 150 kB to 170 kB on 22 Nov 2026 (Kevin: "you can raise it if its ok to do so"). 150 kB was set
// before the app had real video/audio browsing, four detail screens and a global player; it was honest when the
// app was a shell plus one shelf, and unrealistic once Phase 2 began. 170 kB leaves room for the next couple of
// screens while still failing if something genuinely heavy (a charting library, a second icon set, an un-split
// editor) gets pulled into the initial chunk.
import { readdirSync, readFileSync } from "node:fs";
import { gzipSync } from "node:zlib";
import { join } from "node:path";

const BUDGET_KB = Number(process.env.BUNDLE_BUDGET_KB ?? 170);
const ASSETS = join(import.meta.dirname, "..", "..", "internal", "web", "static", "next", "assets");

let files;
try {
  files = readdirSync(ASSETS).filter((name) => name.endsWith(".js"));
} catch {
  console.error(`check-bundle-budget: no build output at ${ASSETS} — run \`npm run build\` first.`);
  process.exit(1);
}

if (files.length === 0) {
  console.error(`check-bundle-budget: ${ASSETS} has no .js chunks — the build produced nothing.`);
  process.exit(1);
}

// zlib's own default gzip level, applied to the emitted bytes: independent of whatever the bundler printed, so the
// check can't drift when Vite's size reporter changes how it rounds or which level it uses.
const measured = files
  .map((name) => ({ name, gz: gzipSync(readFileSync(join(ASSETS, name))).length }))
  .sort((a, b) => b.gz - a.gz);

for (const file of measured) console.log(`  ${(file.gz / 1024).toFixed(2).padStart(8)} kB gz   ${file.name}`);

const totalKb = measured.reduce((sum, file) => sum + file.gz, 0) / 1024;
console.log(`\ntotal JS ${totalKb.toFixed(2)} kB gz (budget ${BUDGET_KB} kB)`);

if (totalKb > BUDGET_KB) {
  console.error(`\nFAIL: ${totalKb.toFixed(2)} kB gz exceeds the ${BUDGET_KB} kB budget by ${(totalKb - BUDGET_KB).toFixed(2)} kB.`);
  console.error("Split a route into its own chunk, drop an un-split dependency, or raise the budget in this file");
  console.error("AND docs/rewrite-plan.md §9 together — never only one of them.");
  process.exit(1);
}

console.log(`ok — ${(BUDGET_KB - totalKb).toFixed(2)} kB of headroom left.`);
