import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

/** Builds both management views under the standalone Nginx prefix. */
export default defineConfig({
  base: "/apps/network-management/",
  plugins: [react()],
});
