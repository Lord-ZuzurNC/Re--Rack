import { execSync } from 'node:child_process';
import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

// The released version and commit (About, SPEC §13): the Docker build passes the last git
// tag and the short commit hash in, a local build asks git, and with neither (no .git, no tag)
// it is a dev build with no commit.
const git = (cmd: string) => {
  try {
    return execSync(`git ${cmd}`, { stdio: ['ignore', 'pipe', 'ignore'] }).toString().trim();
  } catch {
    return '';
  }
};
const version = (process.env.RERACK_VERSION || git('describe --tags --abbrev=0')).replace(/^v/, '') || '0.0.0-dev';
const commit = process.env.RERACK_COMMIT || git('rev-parse --short HEAD');
// The day it was built (About): what is running, when its tag alone does not say.
const built = process.env.RERACK_BUILT || new Date().toISOString().slice(0, 10);

export default defineConfig({
  // Tests compile and resolve Svelte for the client: on the server an $effect never runs and
  // flushSync does nothing (dismiss.svelte.test.ts).
  plugins: [sveltekit({ adapter: adapter(), ...(process.env.VITEST && { dynamicCompileOptions: () => ({ generate: 'client' as const }) }) })],
  ...(process.env.VITEST && { ssr: { resolve: { conditions: ['browser'] } } }),
  define: { __RERACK_VERSION__: JSON.stringify(version), __RERACK_COMMIT__: JSON.stringify(commit), __RERACK_BUILT__: JSON.stringify(built) },
  // `npm run dev` talks to a backend already running on :2463 (e.g. docker compose).
  server: { proxy: { '/api': 'http://localhost:2463' } }
});
