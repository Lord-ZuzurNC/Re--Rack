import { execSync } from 'node:child_process';
import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

// The released version (About, DESIGN §13): the Docker build passes the git tag in, a local
// build asks git, and with neither (no .git, no tag) it is a dev build.
const describe = () => {
  try {
    return execSync('git describe --tags', { stdio: ['ignore', 'pipe', 'ignore'] }).toString().trim();
  } catch {
    return '';
  }
};
const version = (process.env.RERACK_VERSION || describe()).replace(/^v/, '') || '0.0.0-dev';

export default defineConfig({
  plugins: [sveltekit({ adapter: adapter() })],
  define: { __RERACK_VERSION__: JSON.stringify(version) },
  // `npm run dev` talks to a backend already running on :2463 (e.g. docker compose).
  server: { proxy: { '/api': 'http://localhost:2463' } }
});
