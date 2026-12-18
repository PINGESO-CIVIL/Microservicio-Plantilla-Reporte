import { fileURLToPath, URL } from "node:url"
import vue from "@vitejs/plugin-vue"
import { defineConfig } from "vite"

// Build de librería de @pingeso-civil/plantillas-ui. No incluye la app de desarrollo
// (src/main.ts, src/dev-app) ni Vue, que el consumidor aporta como peerDependency.
export default defineConfig({
  plugins: [vue()],
  resolve: { alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) } },
  build: {
    outDir: "dist-lib",
    emptyOutDir: true,
    lib: {
      entry: fileURLToPath(new URL("./src/index.ts", import.meta.url)),
      formats: ["es"],
      fileName: "plantillas-ui",
      cssFileName: "plantillas-ui",
    },
    rollupOptions: { external: ["vue"] },
  },
})
