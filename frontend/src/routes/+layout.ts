// A static single-page app: pages are prerendered empty shells (one index.html per
// directory, which the Go file server serves) and everything renders in the browser.
export const prerender = true;
export const ssr = false;
export const trailingSlash = 'always';
