import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// In dev, the Go API runs on :8080 (or API_URL) and Vite proxies /api to it.
// In Docker, nginx does the same job.
// Read through globalThis so the config needs no Node type definitions.
const env = (globalThis as { process?: { env: Record<string, string | undefined> } }).process?.env;
const apiURL = env?.API_URL ?? "http://localhost:8080";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    proxy: {
      "/api": apiURL,
    },
  },
});
