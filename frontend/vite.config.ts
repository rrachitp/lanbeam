import { defineConfig } from "vitest/config";

export default defineConfig({
  build: { outDir: "dist", emptyOutDir: true, target: "es2022", chunkSizeWarningLimit: 600 },
  test: {
    environment: "jsdom",
    server: { deps: { inline: ["@material/material-color-utilities"] } },
  },
});
