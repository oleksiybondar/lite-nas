import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

/** Builds the standalone security-tasks UI for its same-origin Nginx mount. */
export default defineConfig({
  base: "/apps/security-tasks/",
  build: {
    emptyOutDir: true,
    outDir: process.env.LITE_NAS_SECURITY_TASKS_UI_OUT_DIR || "../../.build/security-tasks-ui",
  },
  plugins: [react()],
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
