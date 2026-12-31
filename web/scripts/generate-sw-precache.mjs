// Writes sw-precache.json into a finished Vite build with two explicit graphs:
// bootAssets for fast service-worker installation, and assets for the complete
// product graph warmed after activation. The worker publishes a new offline
// shell only after the latter has been staged atomically. The build's own
// plugin (vite.config.ts) calls it for the folder the build wrote, so a build
// given another --outDir carries its list too. It also names the size of
// every build file (sizes), so a copy of one read back shorter is known for
// one a browser kept cut short (public/sw.js, shared-web/src/appFiles.ts).
import { readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { createHash } from 'node:crypto';
import { resolve } from 'node:path';

import { buildFileSizes } from '../../shared-web/build/appFiles.mjs';
import { planOfflineFontFormatSelection } from './sw-precache-font-formats.mjs';
import { publicEntryRoots, startRoots } from './start-chunks.mjs';

export function writeServiceWorkerPrecache(dist) {
  const html = readFileSync(resolve(dist, 'index.html'), 'utf8');
  // An address's file in the build: the shell is the page, and a marked
  // address (the page's icons) is its file without the mark.
  const fileOf = (url) => (url === '/' ? resolve(dist, 'index.html') : resolve(dist, url.slice(1).split('?')[0]));
  const viteManifest = JSON.parse(readFileSync(resolve(dist, '.vite/manifest.json'), 'utf8'));
  // The page's icon and touch icon at the addresses its head names, marked
  // with their pictures (app-icon-addresses.mjs): kept by those addresses, as
  // the page asks for them.
  const pageIcons = ['icon', 'apple-touch-icon'].map((rel) => {
    const named = html.match(new RegExp(`<link rel="${rel}" href="(/[^"]+)"`));
    if (!named) throw new Error(`The page names no ${rel}; refusing a precache without it.`);
    return named[1];
  });
  const brandAssets = [
    ...pageIcons,
    '/favicon.ico', '/favicon-16.png', '/favicon-32.png',
    '/icon-48.png', '/icon-96.png', '/mark-128.png', '/icon-192.png', '/icon-512.png',
    '/icon-maskable-192.png', '/icon-maskable-384.png', '/icon-maskable-512.png',
    '/apple-touch-icon.png', '/manifest.webmanifest', '/manifest-dark.webmanifest',
  ];
  // The services' own icons at the sizes a screen draws them (shared-web/src/serviceIcons.ts): the start screen drawn
  // without the server showed four broken pictures.
  const serviceIcons = readdirSync(resolve(dist, 'service-icons')).filter((name) => Number(/^[a-z]+-(\d+)\.png$/.exec(name)?.[1]) <= 128)
    .map((name) => `/service-icons/${name}`);
  const bootAssets = new Set(
    [
      // The loading screen's mark is the page's own (page-own-parts.mjs).
      pageIcons[0], '/manifest.webmanifest', '/manifest-dark.webmanifest',
      ...[...html.matchAll(/(?:src|href)="(\/assets\/[^"]+)"/g)].map((match) => match[1]),
      // Synchronous root scripts (for example the CSP-safe pre-paint theme
      // initializer) are part of the app shell just as much as hashed modules.
      // Without precaching them, a cached navigation fails its first offline
      // reload even though the module graph itself is present.
      ...[...html.matchAll(/<script[^>]+src="(\/(?!\/)[^"]+)"/g)].map((match) => match[1]),
    ]
  );

  function includeManifestEntry(
    key,
    target,
    includeDynamic,
    seen = new Set(),
    excludedEntries = new Set(),
  ) {
    if (!key || seen.has(key) || excludedEntries.has(key)) return;
    seen.add(key);
    const entry = viteManifest[key];
    if (!entry) return;
    if (entry.file) target.add('/' + entry.file);
    for (const css of entry.css ?? []) target.add('/' + css);
    for (const asset of entry.assets ?? []) target.add('/' + asset);
    for (const imported of entry.imports ?? []) {
      includeManifestEntry(imported, target, includeDynamic, seen, excludedEntries);
    }
    if (includeDynamic) {
      for (const imported of entry.dynamicImports ?? []) {
        includeManifestEntry(imported, target, true, seen, excludedEntries);
      }
    }
  }

  const languageEntries = Object.keys(viteManifest).filter((key) =>
    /^src\/locales\/[^/]+\.ts$/.test(key)
  );
  if (languageEntries.length === 0) {
    throw new Error('No language catalog chunks were emitted; refusing an incomplete offline precache.');
  }
  const entryKey = Object.keys(viteManifest).find((key) => viteManifest[key]?.isEntry);
  if (!entryKey) throw new Error('No Vite application entry was emitted.');
  includeManifestEntry(entryKey, bootAssets, false);
  // Only precache the fallback (en) and primary product language (ko) as boot
  // assets. Other language chunks are lazy-loaded and runtime-cached on demand;
  // if one is not cached during an offline boot, i18next falls back to the
  // already-precached English catalog.
  const PRECACHE_LANGUAGES = new Set(['en', 'ko']);
  const bootLanguageEntries = languageEntries.filter((key) => {
    const code = key.replace(/^src\/locales\/([^/]+)\.ts$/, '$1');
    return PRECACHE_LANGUAGES.has(code);
  });
  for (const key of bootLanguageEntries) includeManifestEntry(key, bootAssets, false);

  // A worker starts controlling only after the first page load. Browser HTTP
  // cache is not an offline contract, so precache every reachable PRODUCT lazy
  // module (route chunks, Editor/DatabaseView, and nested feature chunks) instead
  // of assuming the first visit's uncontrolled requests remain available. Do not
  // let the entry module's import.meta.glob pull every optional language chunk
  // into that graph; those remain on-demand runtime-cache entries, and so do the
  // emoji picker's names in each language (shared-web/src/emojiNames/<language>.json).
  const assets = new Set([...bootAssets, ...brandAssets, ...serviceIcons]);
  // public typography fonts stay runtime-cached on demand. They are deliberately
  // outside Vite's module manifest so an offline warm never downloads every CJK
  // locale family; covered glyphs become durable after their same-origin use.
  const deferredLanguageEntries = new Set([
    ...languageEntries.filter((key) => !bootLanguageEntries.includes(key)),
    ...Object.keys(viteManifest).filter((key) => /(?:^|\/)src\/emojiNames\/[^/]+\.json$/.test(key)),
  ]);
  includeManifestEntry(entryKey, assets, true, new Set(), deferredLanguageEntries);
  // What draws a diagram is built apart (vite.config.ts), so the manifest names none of it.
  const diagramAssets = readdirSync(resolve(dist, 'assets')).filter((name) => /^diagram-.*\.js$/.test(name)).map((name) => `/assets/${name}`);
  if (diagramAssets.length === 0) throw new Error('The build wrote no code that draws a diagram; name its files as vite.config.ts does now.');
  for (const asset of diagramAssets) assets.add(asset);
  const fontFormatSelection = planOfflineFontFormatSelection(viteManifest, assets, bootAssets);
  for (const asset of fontFormatSelection.removedAssets) assets.delete(asset);

  // The code a page draws with past the boot — the reading view and editor,
  // the signed-in product, a database view (start-chunks.mjs) — which a new
  // build's worker keeps before the rest: kept in the list's order, the
  // reading view came near the end of a new build's 190 changed files, and
  // a tab opened while the worker kept them fetched it alone, a megabyte
  // over the link the worker was using (2026-12-14, NAS-class link).
  const startAssets = new Set();
  for (const path of Object.values(startRoots).flat()) {
    includeManifestEntry(`src/${path}`, startAssets, false, new Set(), deferredLanguageEntries);
  }
  // Its code alone, in the order the screens import it (the fonts a style
  // names come when a page shows what uses them).
  for (const asset of [...startAssets]) {
    if (bootAssets.has(asset) || !assets.has(asset) || !/\.(js|css)$/.test(asset)) startAssets.delete(asset);
  }

  // What a share link's and a published site's screen draw with past the
  // boot, and a database view's: the server names them in that address's
  // page, so a first visit fetches them beside the boot
  // (public_entry_preloads.go).
  const entryAssets = {};
  for (const [name, path] of Object.entries(publicEntryRoots)) {
    const files = new Set();
    includeManifestEntry(`src/${path}`, files, false, new Set(), deferredLanguageEntries);
    entryAssets[name] = [...files].filter((asset) => !bootAssets.has(asset) && assets.has(asset) && /\.(js|css)$/.test(asset));
    if (!entryAssets[name].some((asset) => asset.endsWith('.js'))) {
      throw new Error(`generate-sw-precache.mjs: ${path} has no code of its own past the boot; name the screen the ${name} address starts at now.`);
    }
  }

  const sortedAssets = ['/', ...Array.from(assets).sort()];
  const versionHash = createHash('sha256');
  for (const url of sortedAssets) {
    const file = fileOf(url);
    versionHash.update(url);
    versionHash.update('\0');
    versionHash.update(readFileSync(file));
    versionHash.update('\0');
  }

  // Every file the build wrote under assets/, kept or not, by its address
  // (the one list every app's build makes, shared-web/build/appFiles.mjs).
  const sizes = buildFileSizes(dist, '/');

  const manifest = {
    version: versionHash.digest('hex').slice(0, 24),
    assets: sortedAssets,
    bootAssets: ['/', ...Array.from(bootAssets).sort()],
    startAssets: Array.from(startAssets),
    entryAssets,
    sizes,
  };
  const workerPath = resolve(dist, 'sw.js');
  const workerSource = readFileSync(workerPath, 'utf8');
  const workerGenerationDeclaration =
    /const BUILD_GENERATION = \/\*__LEAFEN_SW_BUILD_GENERATION__\*\/ "[A-Za-z0-9_-]{1,64}";/g;
  const workerGenerationMatches = [...workerSource.matchAll(workerGenerationDeclaration)];
  if (workerGenerationMatches.length !== 1) {
    throw new Error(
      'Expected exactly one service-worker build-generation declaration; found ' +
        workerGenerationMatches.length + '.',
    );
  }
  writeFileSync(
    workerPath,
    workerSource.replace(
      workerGenerationDeclaration,
      'const BUILD_GENERATION = /*__LEAFEN_SW_BUILD_GENERATION__*/ ' +
        JSON.stringify(manifest.version) + ';',
    ),
  );
  writeFileSync(
    resolve(dist, 'sw-precache.json'),
    JSON.stringify(manifest, null, 2) + '\n'
  );
  const rawBytes = (urls) => urls.reduce((total, url) => total + readFileSync(fileOf(url)).byteLength, 0);
  const bootBytes = rawBytes(manifest.bootAssets);
  const totalBytes = rawBytes(manifest.assets);
  const removedFontBytes = rawBytes(fontFormatSelection.removedAssets);
  console.log(
    'sw-precache.json: install ' + manifest.bootAssets.length + ' entries / ' + bootBytes +
      ' raw bytes; background ' + (manifest.assets.length - manifest.bootAssets.length) +
      ' entries / ' + (totalBytes - bootBytes) + ' raw bytes; full ' + manifest.assets.length +
      ' entries / ' + totalBytes + ' raw bytes (' + bootLanguageEntries.length +
      ' boot language chunks; ' + fontFormatSelection.removedAssets.length +
      ' redundant font formats / ' + removedFontBytes + ' raw bytes omitted)'
  );
}
