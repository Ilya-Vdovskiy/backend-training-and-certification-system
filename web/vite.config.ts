import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";
export default defineConfig({
  plugins: [vue()],
  server: {
    port: Number(process.env.FRONTEND_PORT || "5173"),
    strictPort: true,
    proxy: {
      "/api": {
        target: `http://127.0.0.1:${process.env.SERVER_ADDR?.match(/:(\d+)$/)?.[1] || "8080"}`,
        changeOrigin: false,
      },
    },
  },
});
