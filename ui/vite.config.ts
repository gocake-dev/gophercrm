import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

const apiOrigin = process.env.VITE_API_ORIGIN || 'http://127.0.0.1:8765';

export default defineConfig({
  plugins: [react()],
  server: {
    host: '127.0.0.1',
    port: Number(process.env.PORT || 5173),
    proxy: {
      '/api/v1': {
        target: apiOrigin,
        changeOrigin: true,
      },
    },
  },
  preview: {
    host: '127.0.0.1',
    port: Number(process.env.PORT || 4173),
    proxy: {
      '/api/v1': {
        target: apiOrigin,
        changeOrigin: true,
      },
    },
  },
});
