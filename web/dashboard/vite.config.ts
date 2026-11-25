import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import tailwindcss from '@tailwindcss/vite'

// In development (`npm run dev`), API calls go to a dashboard backend running
// locally on port 8090. Override with DASHBOARD_API, e.g. http://localhost:18090.
export default defineConfig({
  plugins: [svelte(), tailwindcss()],
  build: {
    outDir: 'dist',
    // Keep dist/.gitkeep so the Go embed still compiles after a clean build.
    emptyOutDir: false,
  },
  server: {
    proxy: {
      '/api': process.env.DASHBOARD_API ?? 'http://localhost:8090',
    },
  },
})
