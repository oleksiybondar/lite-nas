import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

/** Builds a portable static viewer that can be served at any path. */
export default defineConfig({
  base: "./",
  build: { outDir: "../../.build/network-topology", emptyOutDir: true },
  plugins: [react()],
});
