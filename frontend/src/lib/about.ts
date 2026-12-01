// What the About page shows (DESIGN §13). VERSION is MAJOR.MINOR.PATCH plus a stage suffix
// ("b" for beta), the git tag without its "v": vite.config.ts injects it at build time from
// RERACK_VERSION (the Docker build) or `git describe --tags`, "0.0.0-dev" with neither.
declare const __RERACK_VERSION__: string;

export const APP_NAME = 'Re::Rack';
export const REPO_URL = 'https://github.com/Lord-ZuzurNC/Re--Rack';
export const VERSION = __RERACK_VERSION__;
