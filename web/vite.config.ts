import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// Phase 1 (plan docs/rewrite-plan.md §8): builds to internal/web/static/next/ (gitignored), the Go server's
// existing //go:embed already picks it up and serves it at /next/ until cutover (§11), so base must match.
export default defineConfig({
  plugins: [react()],
  base: "/next/",
  build: {
    outDir: "../internal/web/static/next",
    emptyOutDir: true,
  },
});
