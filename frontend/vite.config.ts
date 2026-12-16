import { writeFileSync } from "node:fs";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import wails from "@wailsio/runtime/plugins/vite";
import { defineConfig } from "vite";

// Keep dist/.gitkeep so `go build` works before the first frontend build.
const keepDist = { name: "keep-dist", closeBundle: () => writeFileSync("dist/.gitkeep", "") };

export default defineConfig({
  server: { host: "127.0.0.1", port: Number(process.env.WAILS_VITE_PORT) || 9245, strictPort: true },
  build: { target: "es2022" },
  plugins: [react(), tailwindcss(), wails("./bindings"), keepDist],
});
