// What the About page shows (SPEC §13). VERSION is MAJOR.MINOR.PATCH plus a stage suffix
// ("b" for beta), the last git tag without its "v"; COMMIT the short hash of the commit built.
// vite.config.ts injects both at build time from RERACK_VERSION/RERACK_COMMIT (the Docker
// build) or git itself: "0.0.0-dev" and no commit with neither.
declare const __RERACK_VERSION__: string;
declare const __RERACK_COMMIT__: string;
declare const __RERACK_BUILT__: string;

export const APP_NAME = 'Re::Rack';
export const REPO_URL = 'https://github.com/Lord-ZuzurNC/Re--Rack';
export const VERSION = __RERACK_VERSION__;
export const COMMIT = __RERACK_COMMIT__;
export const BUILT = __RERACK_BUILT__;

/** Whether `version` carries the beta stage suffix, the "b" About explains. */
export const isBeta = (version: string): boolean => /\db$/.test(version);
