/// <reference types="vitest/config" />
import { svelte } from '@sveltejs/vite-plugin-svelte';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';

// The Go binary embeds the build output (internal/webui).
// In dev, Vite serves the UI and forwards /api to the Go backend.
export default defineConfig({
  plugins: [tailwindcss(), svelte()],
  build: {
    outDir: '../internal/webui/static/app',
    emptyOutDir: true,
    assetsInlineLimit: 0, // no data: URLs for scripts; keeps the CSP strict
  },
  server: {
    host: '127.0.0.1',
    port: 5173,
    strictPort: true,
    proxy: {
      '/api': { target: 'http://127.0.0.1:8787' },
    },
  },
  test: {
    environment: 'node',
    css: { include: [/app\.css/] }, // the contrast test reads the tokens
    include: ['src/**/*.test.ts'],
  },
});
