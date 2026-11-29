import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

export default defineConfig({
  plugins: [sveltekit({ adapter: adapter() })],
  // `npm run dev` talks to a backend already running on :2463 (e.g. docker compose).
  server: { proxy: { '/api': 'http://localhost:2463' } }
});
