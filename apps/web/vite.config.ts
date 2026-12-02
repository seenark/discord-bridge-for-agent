import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import { varlockVitePlugin } from "@varlock/vite-integration";
import react from "@vitejs/plugin-react";
import { VitePWA } from "vite-plugin-pwa";
import { defineConfig } from "vite-plus";

// Paths owned by the Go server. The SPA shell must never intercept or cache them.
const SERVER_PATHS = ["/api", "/mcp", "/healthz"];
const SERVER_ORIGIN = "http://localhost:8080";

export default defineConfig({
  server: {
    port: 3001,
    proxy: Object.fromEntries(SERVER_PATHS.map((path) => [path, SERVER_ORIGIN])),
  },
  resolve: {
    tsconfigPaths: true,
  },
  plugins: [
    varlockVitePlugin({ ssrInjectMode: "auto-load" }),
    tailwindcss(),
    tanstackRouter({
      target: "react",
      autoCodeSplitting: true,
    }),
    react(),
    VitePWA({
      registerType: "autoUpdate",
      workbox: {
        // App shell only. No runtimeCaching entries: /api and /mcp are never cached.
        globPatterns: ["**/*.{js,css,html,png,svg,ico,woff2}"],
        navigateFallback: "index.html",
        navigateFallbackDenylist: SERVER_PATHS.map((path) => new RegExp(`^${path}(/|$)`)),
      },
      manifest: {
        name: "Relay",
        short_name: "Relay",
        description: "Review and approve agent-drafted Discord replies.",
        theme_color: "#0f766e",
        background_color: "#f6f9f8",
        display: "standalone",
        start_url: "/",
        scope: "/",
      },
      pwaAssets: {
        config: true,
        overrideManifestIcons: true,
        includeHtmlHeadLinks: false,
      },
      // The dev service worker would sit in front of the dev proxy.
      devOptions: { enabled: false },
    }),
  ],
});
