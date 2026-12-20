import { defineConfig } from 'vite'

// Built files are committed (../dist) and embedded with go:embed, so names
// carry no hash: a rebuild with the same lockfile gives the same files, and
// CI can check that dist is up to date.
export default defineConfig({
  base: './',
  build: {
    outDir: '../dist',
    emptyOutDir: true,
    assetsDir: 'assets',
    rollupOptions: {
      output: {
        entryFileNames: 'assets/console.js',
        chunkFileNames: 'assets/[name].js',
        assetFileNames: 'assets/[name][extname]',
      },
    },
  },
  server: {
    // `npm run dev` with `mockpit run` on 4010: the API is proxied
    proxy: { '/__console/api': 'http://localhost:4010' },
  },
})
