import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import { svelteTesting } from "@testing-library/svelte/vite";
import wails from "@wailsio/runtime/plugins/vite";

// https://vitejs.dev/config/
export default defineConfig({
  // `$lib` is src/lib: components and other lib folders import shared modules through it (tsconfig.json has the same path).
  resolve: { alias: { $lib: fileURLToPath(new URL("./src/lib", import.meta.url)) } },
  build: {
    rolldownOptions: {
      output: {
        // The code editor and the libraries (Svelte, the Wails runtime) change far less often than the app's own code, and are
        // each a large part of it: in chunks of their own the app's code is no longer one 1.5 MB file that Vite warns about.
        // Before: everything the first screen needs was in one chunk (the editor alone was a third of it).
        codeSplitting: {
          groups: [
            { name: "codemirror", test: /node_modules[\\/](@codemirror|@lezer|codemirror|style-mod|w3c-keyname|crelt|@marijn)[\\/]/, priority: 20 },
            { name: "vendor", test: /node_modules[\\/]/, priority: 10 },
          ],
        },
      },
    },
  },
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  // svelteTesting makes Svelte resolve to its browser build and removes what a test rendered when it ends. It is
  // only for the tests: the app's own build does not load it. Most tests run in Node; a test that needs a DOM says so
  // on its first line (`// @vitest-environment happy-dom`).
  plugins: [svelte(), wails("./bindings"), ...(process.env.VITEST ? [svelteTesting()] : [])],
});
