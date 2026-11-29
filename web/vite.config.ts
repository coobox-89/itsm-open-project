import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    proxy: { "/api": "http://localhost:8080", "/healthz": "http://localhost:8080" },
  },
  // Relative asset paths: the same build works at the domain root and under a sub-path (GitHub Pages).
  base: "./",
  build: { outDir: "dist", emptyOutDir: true },
});
