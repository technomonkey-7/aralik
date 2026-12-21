/// <reference types="vitest/config" />
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { writeFileSync } from "node:fs";

// dist/.gitkeep depoda durur: go:embed klasörü ön yüz derlenmeden de bulsun (go test ./...).
const gitkeep = { name: "gitkeep", closeBundle: () => writeFileSync("dist/.gitkeep", "") };

export default defineConfig({
  plugins: [react(), tailwindcss(), gitkeep],
  build: { outDir: "dist", emptyOutDir: true, assetsInlineLimit: 0 },
  test: {
    environment: "jsdom",
    globals: true,
    setupFiles: ["./src/test/kur.ts"],
    css: false,
  },
});
