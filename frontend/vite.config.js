import { defineConfig, loadEnv } from 'vite';
import react from '@vitejs/plugin-react';

// Browser hanya bicara ke server Go lewat /api (satu origin, tanpa CORS).
// Dev: proxy ini. Produksi: Go menyajikan dist/ sendiri (FRONTEND_DIR) atau Nginx meneruskan /api ke Go.
export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '');
  return {
    plugins: [react()],
    server: {
      proxy: {
        '/api': { target: env.API_PROXY_TARGET || env.LARAVEL_PROXY_TARGET || 'http://127.0.0.1:8000', changeOrigin: true },
      },
    },
  };
});
