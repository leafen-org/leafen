import react from "@vitejs/plugin-react";
import { resolve } from "node:path";
import { defineConfig } from "vite";

// The row of tabs of the app's window (window-tabs.html), built by itself
// beside the app, into the app's folder: a page of some tens of kilobytes the
// window opens with, which the app's own first screens, and what is checked
// of them, know nothing of.
export default defineConfig({
  plugins: [react()],
  resolve: { alias: { "@": resolve(__dirname, "src") }, dedupe: ["react"] },
  publicDir: false,
  build: {
    emptyOutDir: false,
    assetsDir: "assets/window-tabs",
    cssTarget: ["chrome111", "edge111", "safari16.4"],
    reportCompressedSize: false,
    rolldownOptions: { input: resolve(__dirname, "window-tabs.html") },
  },
});
