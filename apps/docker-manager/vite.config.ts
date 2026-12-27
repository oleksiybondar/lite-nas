import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

/** Builds the standalone Docker UI for its same-origin Nginx mount. */
export default defineConfig({
  base: "/apps/docker-manager/",
  build: {
    emptyOutDir: true,
    outDir: process.env.LITE_NAS_DOCKER_MANAGER_UI_OUT_DIR || "../../.build/docker-manager-ui",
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
