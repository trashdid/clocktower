import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig, type Plugin } from 'vite';

const backendTarget = process.env.CLOCKTOWER_DEV_BACKEND_URL || 'http://127.0.0.1:3000';

const CUSTOM_CSS_LINK_RE = /<link\b[^>]*\bhref=["']\/custom\.css["'][^>]*>\s*/gi;
const CUSTOM_CSS_LINK = '<link rel="stylesheet" href="/custom.css" />';

export function ensureCustomCssLast(html: string): string {
  const stripped = html.replace(CUSTOM_CSS_LINK_RE, '');
  if (/<\/head>/i.test(stripped)) {
    return stripped.replace(/<\/head>/i, `  ${CUSTOM_CSS_LINK}\n  </head>`);
  }
  return `${stripped}\n${CUSTOM_CSS_LINK}`;
}

export function customCssLastPlugin() {
  const plugin = {
    name: 'clocktower-custom-css-last' as const,
    enforce: 'post' as const,
    transformIndexHtml: {
      order: 'post' as const,
      handler(this: void, html: string, _ctx?: { path: string; filename: string }): string {
        void _ctx;
        return ensureCustomCssLast(html);
      },
    },
  };
  const checked: Plugin = plugin;
  void checked;
  return plugin;
}

export default defineConfig({
  plugins: [react(), tailwindcss(), customCssLastPlugin()],
  server: {
    proxy: {
      '/api': { target: backendTarget, changeOrigin: true },
      '/auth': { target: backendTarget, changeOrigin: true },
      '/icons': { target: backendTarget, changeOrigin: true },
      '/custom.css': { target: backendTarget, changeOrigin: true },
      '/healthz': { target: backendTarget, changeOrigin: true },
    },
  },
  build: {
    outDir: 'dist',
  },
});
