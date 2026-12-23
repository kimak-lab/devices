import { defineConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import wails from "@wailsio/runtime/plugins/vite";

export default defineConfig({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
    // The translations in internal/i18n are shared with the Go code.
    fs: { allow: [".", "../internal/i18n"] },
  },
  plugins: [svelte(), wails("./bindings")],
});
