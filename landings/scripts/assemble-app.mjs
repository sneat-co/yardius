// Merge the Angular app build into the landing `dist/` to produce the single
// distribution Cloudflare static assets serve.
//
// The app is root-mounted and owns `dist/index.html`: the SPA shell that
// assets.not_found_handling "single-page-application" serves (200, URL kept) for
// every path without a file. The landing home moves to `dist/landing.html` and
// public/_redirects rewrites exactly `/` to it. No Worker script.
// Angular's hashed JS/CSS and `assets/` do not collide with Astro's `_astro/`.
//
// Run AFTER `astro build` (writes dist/) and the app build (writes browser/).
import { access, cp, readFile, rename } from 'node:fs/promises';
import { sep } from 'node:path';

// This template is a single Nx workspace: the app builds to
// <repo-root>/dist/apps/yardius-app/browser, and landings/ is one level down.
const BROWSER = '../dist/apps/yardius-app/browser';
const DIST = './dist';

try {
  await access(`${BROWSER}/index.html`);
} catch {
  throw new Error(
    `App build not found at ${BROWSER}/index.html — run the app build first ` +
      `(pnpm run build:app).`,
  );
}

// Assemble exactly once per astro build: a second run would move the app shell
// over the landing home.
const home = await readFile(`${DIST}/index.html`, 'utf8');
if (home.includes('<yardius-root')) {
  throw new Error(
    `${DIST}/index.html is already the app shell — rerun astro build first.`,
  );
}

// The landing home leaves the root index.html to the app shell. `landing.html`
// is served at `/landing`, the `/` rewrite target in public/_redirects.
await rename(`${DIST}/index.html`, `${DIST}/landing.html`);

// Copy the app build into dist without any index.html, then place the app's
// root index.html: the SPA shell.
await cp(BROWSER, DIST, {
  recursive: true,
  force: true,
  filter: (src) => !src.endsWith(`${sep}index.html`),
});
await cp(`${BROWSER}/index.html`, `${DIST}/index.html`, { force: true });

console.log(
  'Assembled Angular app into landing dist (SPA shell: dist/index.html, ' +
    'landing home: dist/landing.html).',
);
