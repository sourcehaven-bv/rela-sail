/// <reference types="vitest/config" />
import { defineConfig, type Plugin } from "vite";

// The dev server proxies the Halyard API to a running rela-sail. The proxy
// keeps the browser's Origin, so start rela-sail with
// `-allowed-origin http://localhost:5176`.
const target = process.env["RELA_HALYARD_URL"] || "http://localhost:8080";

// Emits dist/.gitkeep: git tracks it so that the Go embed of dist/ compiles
// before the first build, and emptyOutDir would delete it otherwise.
function keepDist(): Plugin {
  return {
    name: "keep-dist",
    apply: "build",
    generateBundle() {
      this.emitFile({ type: "asset", fileName: ".gitkeep", source: "" });
    },
  };
}

export default defineConfig({
  root: import.meta.dirname,
  base: "/",
  plugins: [keepDist()],
  // One copy of Lit and of the core, shared by the client and the renderers.
  resolve: { dedupe: ["lit", "@sourcehaven/halyard"] },
  build: {
    outDir: "dist",
    emptyOutDir: true,
    assetsDir: "assets",
  },
  server: {
    port: Number(process.env["VITE_PORT"] || 5176),
    proxy: { "/api/halyard": { target } },
  },
  test: {
    environment: "happy-dom",
    include: ["src/**/*.test.ts"],
  },
});
