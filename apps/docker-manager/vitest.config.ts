import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

/** Runs the standalone Docker UI's browser tests. */
export default defineConfig({
  plugins: [react()],
  test: { environment: "jsdom", setupFiles: ["tests/setup.ts"] },
});
