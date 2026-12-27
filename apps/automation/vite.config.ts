import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";
import { createViteAliases } from "./vite.aliases";

/** Builds the same-origin standalone Automation app. */
export default defineConfig({
  base: "/apps/automation/",
  build: {
    emptyOutDir: true,
    outDir: process.env.LITE_NAS_AUTOMATION_UI_OUT_DIR || "../../.build/automation-ui",
  },
  plugins: [react()],
  resolve: { alias: createViteAliases(__dirname) },
  server: {
    proxy: {
      "/api": {
        changeOrigin: true,
        target: process.env.LITE_NAS_WEB_GATEWAY_ORIGIN || "http://127.0.0.1:9090",
      },
      "/f/": {
        target: process.env.LITE_NAS_FILE_SERVICE_ORIGIN || "http://127.0.0.1:8082",
        rewrite: (path) => path.slice(2),
      },
    },
  },
});
