#!/usr/bin/env node

// The web build: every check and generator check at once, then the type
// check and the bundle at once (one after another where memory is short, see
// below). Run one after another they took 72 seconds;
// at once 14 (on a busy machine: checks 16 s → 3.5 s,
// the type check 38–47 s on TypeScript 5.9 → 4–6 s on 7, beside vite's 10).
//
// The type check runs TypeScript 7 (the `typescript7` dependency) by its
// path: `typescript` stays 5.9 for the scripts that use its API
// (check-module-cycles.mjs), whose API TypeScript 7 gives from 7.1, and its
// `tsc` keeps the name in node_modules/.bin. That 5.9 `tsc` is not the type
// check: its older DOM types judge some code otherwise (2026-11-11: it took
// navigator.locks.request to answer a promise of the callback's promise), and
// it calls a JSX attribute given twice (TS2783) when a later
// `{...(cond ? props : {})}` may give it again, where 7 calls it only for a
// spread that always does (a value given in one expression passes both). So
// the type check is `typeCheck` below, run alone by `npm run typecheck`
// (node scripts/build.mjs --types).
//
// A check that fails fails the build, its output shown; none waits on
// another, as none writes what another reads. A check in Go runs with the go
// on the path, as the Docker image's web stage has.

import { spawn } from "node:child_process";
import { availableParallelism, totalmem } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
// The build stops here, saying what to run, where the messenger's, the drive's or the office's folder isn't here.
import "../../scripts/app-repositories.mjs";

const web = resolve(dirname(fileURLToPath(import.meta.url)), "..");

/**
 * Each check, as the arguments to node from the web folder, or as another
 * program, its arguments and the folder it runs in, from the web folder.
 */
export const buildChecks = [
  ["scripts/check-translation-keys.mjs"],
  ["scripts/check-korean-catalog.mjs"],
  // Each event of the audit logs says what it did, and a new one is told so here.
  ["scripts/check-audit-lines.mjs"],
  ["scripts/check-korean-copy.mjs"],
  ["scripts/check-english-copy.mjs"],
  ["scripts/check-number-plurals.mjs"],
  ["../scripts/check-server-english-copy.mjs"],
  // A server word holding a format verb is read as a fmt format.
  { command: "go", args: ["run", "./scripts/check-word-formats"], cwd: ".." },
  // A helper that may write the answer says so beside its error.
  { command: "go", args: ["run", "./scripts/check-written-answers"], cwd: ".." },
  // A refusal says its code and why, and a known cause is never told to try again.
  { command: "go", args: ["run", "./scripts/check-refusal-answers"], cwd: ".." },
  // Every connection out of the server passes the one switch for a closed network.
  { command: "go", args: ["run", "./scripts/check-outward-connections"], cwd: ".." },
  // A database read's error is never dropped, nor folded into nothing there.
  { command: "go", args: ["run", "./scripts/check-dropped-reads"], cwd: ".." },
  // No read of the database waits for a connection behind a query's rows still open.
  { command: "go", args: ["run", "./scripts/check-open-rows"], cwd: ".." },
  // An answer's number or bool leaves its zero out by omitzero, which the answers' JSON takes.
  { command: "go", args: ["run", "./scripts/check-answer-zero-tags"], cwd: ".." },
  // The documents and the services beside them reach each other only through the account package and their APIs.
  { command: "go", args: ["run", "./scripts/check-service-boundaries"], cwd: ".." },
  // The app platform's guide, what a manifest and a worker's calls may hold, and the SDK say the same.
  { command: "go", args: ["run", "./scripts/check-app-guide"], cwd: ".." },
  // The documents' screens, the other apps' and the thin layer they share (shared-web) keep apart.
  ["../scripts/check-web-app-boundaries.mjs"],
  // Every PDF a screen draws opens in one place, with the letters' tables Korean ones need.
  ["../scripts/check-pdf-openings.mjs"],
  ["../scripts/check-screen-words.mjs"],
  ["../scripts/check-app-screen-words.mjs"],
  ["../scripts/check-setup-link-directions.mjs"],
  ["../scripts/check-statement-values.mjs"],
  // A word the server writes into a contract's field of words is one it names.
  ["../scripts/check-wire-values.mjs"],
  ["../scripts/check-not-found-codes.mjs"],
  // No line points at the maintainers' private notes, which the repository doesn't carry.
  ["../scripts/check-private-doc-markers.mjs"],
  // Code isn't packed onto few lines: an import a line, at most 200 characters of code a line.
  ["../scripts/check-packed-lines.mjs"],
  // A comment left between tags is drawn on the screen as words, in every service.
  ["../scripts/check-comment-words.mjs"],
  ["scripts/check-raw-error-text.mjs"],
  // Two translated sentences meet with the gap their language calls for (src/lib/sentenceGap.ts).
  ["scripts/check-sentence-joins.mjs"],
  ["scripts/check-word-pieces.mjs"],
  // A button, a menu or a settings section is called by the name it has now, in every service's lines.
  ["scripts/check-named-places.mjs"],
  // What a program reads (a date's picture) isn't among the words, which are translated.
  ["scripts/check-program-words.mjs"],
  // A failure's fields are read so that reading them can't fail (src/lib/errorField.ts).
  ["scripts/check-error-field-reads.mjs"],
  ["scripts/check-menu-edges.mjs"],
  ["scripts/check-button-line.mjs"],
  ["scripts/check-logical-direction.mjs"],
  ["scripts/check-composition-keys.mjs"],
  ["scripts/check-late-field-focus.mjs"],
  ["scripts/check-late-values.mjs"],
  ["scripts/check-overlay-kinds.mjs"],
  ["scripts/check-page-names.mjs"],
  ["scripts/check-css-tokens.mjs"],
  ["scripts/check-css-sibling-invalidation.mjs"],
  ["scripts/check-css-pseudo-invalidation.mjs"],
  ["scripts/check-css-order-overrides.mjs"],
  ["scripts/check-css-reach-into-parts.mjs"],
  ["scripts/check-css-token-roles.mjs"],
  ["scripts/check-css-module-classes.mjs"],
  ["scripts/check-window-heights.mjs"],
  ["scripts/check-module-cycles.mjs"],
  ["scripts/check-current-target-reads.mjs"],
  // Every render calls the same hooks in the same order: none behind a condition, a loop or an early return.
  ["scripts/check-hook-order.mjs"],
  ["scripts/check-settings-search-index.mjs"],
  ["scripts/generate-editor-styles.mjs", "--check"],
  ["scripts/vendor-typography-fonts.mjs", "--check"],
  ["../scripts/generate-block-move-wire.mjs", "--check"],
  ["../scripts/generate-url-metadata-wire.mjs", "--check"],
  ["../scripts/generate-teamspace-wire.mjs", "--check"],
  ["../scripts/generate-file-transfer-wire.mjs", "--check"],
  ["../scripts/generate-network-reach.mjs", "--check"],
  ["../scripts/generate-reads-sent-as-posts.mjs", "--check"],
  ["../scripts/generate-collaboration-storage-wire.mjs", "--check"],
  ["../scripts/generate-workspace-welcome.mjs", "--check"],
  ["../scripts/generate-desktop-shell-words.mjs", "--check"],
  ["../scripts/generate-server-aliases.mjs", "--check"],
  ["../scripts/generate-mcp-screen-names.mjs", "--check"],
  ["../scripts/generate-builtin-app-words.mjs", "--check"],
  ["../scripts/generate-notion-import-steps.mjs", "--check"],
  ["../scripts/generate-export-property-icons.mjs", "--check"],
  ["../scripts/generate-schema-migration-impact.mjs", "--check"],
  ["../scripts/check-schema-baseline.mjs"],
  ["../scripts/generate-cover-image-wire.mjs", "--check"],
  ["../scripts/generate-page-history-wire.mjs", "--check"],
  ["../scripts/generate-emoji-catalog.mjs", "--check"],
  ["../scripts/generate-emoji-names.mjs", "--check"],
  ["../scripts/generate-zone-city-names.mjs", "--check"],
  ["../scripts/generate-pdf-letters.mjs", "--check"],
  ["../scripts/generate-language-writing.mjs", "--check"],
  ["../scripts/generate-date-words.mjs", "--check"],
  ["../scripts/generate-native-icon-catalog.mjs", "--check"],
  ["../scripts/generate-avatar-icons.mjs", "--check"],
  ["../scripts/generate-database-property-conversion-wire.mjs", "--check"],
  ["../scripts/generate-database-data-source-wire.mjs", "--check"],
  ["../scripts/generate-page-backlinks-wire.mjs", "--check"],
  ["../scripts/generate-page-markdown-wire.mjs", "--check"],
  ["../scripts/generate-enterprise-scim-wire.mjs", "--check"],
  ["../scripts/generate-mcp-oauth-wire.mjs", "--check"],
  ["../scripts/generate-mcp-connection-list-wire.mjs", "--check"],
  ["../scripts/generate-file-security-policy.mjs", "--check"],
  ["../scripts/generate-file-lifecycle-wire.mjs", "--check"],
  ["../scripts/generate-file-usage-report-wire.mjs", "--check"],
  ["../scripts/generate-content-graph-wire.mjs", "--check"],
  ["../scripts/generate-database-row-page-wire.mjs", "--check"],
  ["../scripts/generate-database-toolbar-config-wire.mjs", "--check"],
  ["../scripts/generate-database-mutation-wire.mjs", "--check"],
  ["../scripts/generate-comment-wire.mjs", "--check"],
  ["../scripts/generate-workspace-import-wire.mjs", "--check"],
  ["../scripts/generate-form-wire.mjs", "--check"],
  ["../scripts/generate-database-query-wire.mjs", "--check"],
  ["../scripts/generate-page-permanent-delete-wire.mjs", "--check"],
  ["../scripts/generate-page-duplication-wire.mjs", "--check"],
  ["../scripts/generate-wiki-wire.mjs", "--check"],
  ["../scripts/generate-interactive-automation-wire.mjs", "--check"],
  ["../scripts/generate-database-automation-wire.mjs", "--check"],
  ["../scripts/generate-runtime-config-wire.mjs", "--check"],
  ["../scripts/generate-workspace-membership-wire.mjs", "--check"],
  ["../scripts/generate-organization-wire.mjs", "--check"],
  ["../scripts/generate-notion-admin-token-wire.mjs", "--check"],
  ["../scripts/generate-workspace-search-wire.mjs", "--check"],
  ["../scripts/generate-durable-job-wire.mjs", "--check"],
  ["../scripts/generate-notion-import-wire.mjs", "--check"],
  ["../scripts/generate-administrator-wire.mjs", "--check"],
  ["../scripts/generate-auth-wire.mjs", "--check"],
  // The socket every signed-in screen holds, from contracts/open-screen-wire.json.
  ["../scripts/generate-open-screen-wire.mjs", "--check"],
  // The screens' live connections by plain requests, where a proxy stops WebSockets, and the same in an app's page.
  ["../scripts/generate-live-line-wire.mjs", "--check"],
  ["../scripts/generate-app-frame-live.mjs", "--check"],
  ["../scripts/generate-page-analytics-wire.mjs", "--check"],
  ["../scripts/generate-public-content-wire.mjs", "--check"],
  ["../scripts/generate-public-mutation-wire.mjs", "--check"],
  ["../scripts/generate-workspace-export-wire.mjs", "--check"],
  ["../scripts/generate-instance-product-export-wire.mjs", "--check"],
  ["../scripts/generate-enterprise-saml-wire.mjs", "--check"],
  ["../scripts/generate-enterprise-dlp-wire.mjs", "--check"],
  ["../scripts/generate-enterprise-mcp-governance-wire.mjs", "--check"],
  ["../scripts/generate-enterprise-legal-hold-wire.mjs", "--check"],
  ["../scripts/generate-enterprise-audit-retention-wire.mjs", "--check"],
  ["../scripts/generate-organization-audit-wire.mjs", "--check"],
  ["../scripts/generate-organization-discovery-wire.mjs", "--check"],
  ["../scripts/generate-event-webhook-wire.mjs", "--check"],
  ["../scripts/generate-app-registration-wire.mjs", "--check"],
  ["../scripts/generate-app-platform-wire.mjs", "--check"],
  // Every part of an app's manifest that counts is told before it is installed, on the screen and to an agent's person alike.
  ["../scripts/generate-app-asks.mjs", "--check"],
  // What a person is asked for their yes says one thing in the server's sentence and on the screen, in words the screens have.
  ["../scripts/generate-asked-words.mjs", "--check"],
  // What the messenger's settings are called, in its audit log and where an agent asks to change one.
  ["../scripts/generate-messenger-setting-words.mjs", "--check"],
  // And the drive's, of its console's own list of them.
  ["../scripts/generate-drive-setting-words.mjs", "--check"],
  // A person is named from the one place that knows a deleted account, whose address is no one's to read.
  ["../scripts/check-account-names.mjs"],
  // A person's yes for an hour is to what the question names, so a name says one thing and every action has one.
  ["../scripts/check-asked-names.mjs"],
  // Leafen's own notices say one thing in a push and in the inbox, whose screen says it in its language.
  ["../scripts/generate-notice-words.mjs", "--check"],
  ["../scripts/generate-app-store-commands.mjs", "--check"],
  ["../scripts/generate-app-sdk.mjs", "--check"],
  ["../scripts/generate-database-starter-wire.mjs", "--check"],
  ["../scripts/generate-workspace-activity-wire.mjs", "--check"],
  ["../scripts/generate-view-link-wire.mjs", "--check"],
  ["../scripts/generate-bring-in-wire.mjs", "--check"],
  ["../scripts/generate-deadline-wire.mjs", "--check"],
  ["../scripts/generate-read-log-wire.mjs", "--check"],
  ["../scripts/generate-structure-wire.mjs", "--check"],
  ["../scripts/generate-access-request-wire.mjs", "--check"],
  // The messenger's, the drive's and the office's calls, from the <service>-*-wire.json in their repositories' contracts/.
  ["../scripts/generate-service-wire.mjs", "--check"],
  ["../scripts/generate-native-operation-catalog.mjs", "--check"],
  // What each native route without a contract reads, from its Go source, and that every route said to ask an agent's person asks on every way through its handler.
  { command: "go", args: ["run", "./scripts/native-operation-inputs", "--check"], cwd: ".." },
  ["../scripts/generate-business-calendar.mjs", "--check"],
  ["../scripts/generate-code-languages.mjs", "--check"],
  ["../scripts/check-vendored-libraries.mjs"],
  // The release and packaging scripts run as far as they go without compiling, signing or publishing.
  ["../scripts/check-release-scripts.mjs"],
  ["../scripts/generate-export-katex.mjs", "--check"],
  ["../scripts/generate-code-colors.mjs", "--check"],
  // Leafen's own apps' workers are built again with the Go release each one's go.mod names
  // (Go fetches it when the machine has another) and must come out as committed.
  ["../scripts/build-builtin-apps.mjs", "--check"],
  // An app of Leafen's whose package files changed has a new version, which servers that installed it take.
  ["../scripts/check-app-package-versions.mjs"],
];

// A check that hasn't ended by now is killed and fails the build, which says
// so, rather than holding it without end (one waited nine minutes on a
// child's input); the type check and the bundle have no limit.
const checkLimitMs = 10 * 60_000;

function run(check, { show = false, limitMs = 0 } = {}) {
  const { command, args, cwd } = Array.isArray(check)
    ? { command: process.execPath, args: check, cwd: web }
    : { ...check, cwd: resolve(web, check.cwd) };
  const label = `${Array.isArray(check) ? "node" : command} ${args.join(" ")}`;
  return new Promise((done) => {
    const child = spawn(command, args, { cwd, stdio: show ? "inherit" : ["ignore", "pipe", "pipe"] });
    let output = "";
    child.stdout?.on("data", (chunk) => { output += chunk; });
    child.stderr?.on("data", (chunk) => { output += chunk; });
    const timer = limitMs ? setTimeout(() => {
      child.kill("SIGKILL");
      // A grandchild may still hold the pipes: let go of them.
      child.stdout?.destroy();
      child.stderr?.destroy();
      done({ label, code: 1, output: `${output}did not end in ${limitMs / 60_000} minutes; killed\n` });
    }, limitMs) : undefined;
    const finish = (result) => {
      clearTimeout(timer);
      done(result);
    };
    child.on("error", (error) => finish({ label, code: 1, output: `${output}${error.message}\n` }));
    child.on("close", (code, signal) => finish({ label, code: code ?? (signal ? 1 : 0), output }));
  });
}

async function runAll(list, limit) {
  const results = [];
  let next = 0;
  const lane = async () => {
    while (next < list.length) {
      const args = list[next++];
      results.push(await run(args, { limitMs: checkLimitMs }));
    }
  };
  await Promise.all(Array.from({ length: Math.min(limit, list.length) }, lane));
  return results;
}

function report(failed) {
  for (const result of failed) {
    process.stderr.write(`\n✗ ${result.label} (exit ${result.code})\n${result.output}`);
  }
}

// The type check, over web/tsconfig.json and the files it includes. That
// file's noUnusedLocals and noUnusedParameters fail the build on an import,
// local or parameter nothing reads (a callback's place-held one is named _x).
export const typeCheck = [join(web, "node_modules/typescript7/bin/tsc"), "--noEmit", "-p", join(web, "tsconfig.json")];

if (process.argv.includes("--types")) {
  const result = await run(typeCheck, { show: true });
  process.exit(result.code);
}

const started = Date.now();
const checks = await runAll(buildChecks, Math.max(4, availableParallelism()));
const failedChecks = checks.filter((result) => result.code !== 0);
if (failedChecks.length) {
  report(failedChecks);
  process.stderr.write(`\n${failedChecks.length} of ${buildChecks.length} build checks failed.\n`);
  process.exit(1);
}
const checked = Date.now();
// The type check and the bundle each hold 2.2–3 GB at their peak, so
// together they don't fit in a 4 GiB Docker, the memory
// docs/self-hosting.md asks for: below 6 GiB they run one after another.
const memory = Math.min(totalmem(), process.constrainedMemory?.() || Infinity);
// What follows `npm run build --` goes to vite build, as when the build was
// vite's alone: a build with hidden source maps in a folder of its own
// passes `--sourcemap hidden --outDir <folder> --emptyOutDir`.
const viteArguments = process.argv.slice(2);
const vite = join(web, "node_modules/vite/bin/vite.js");
// The app window's row of tabs is a small bundle of its own, put beside the app's once that is there (vite.windowTabs.config.ts).
const bundling = async () => {
  const app = await run([vite, "build", ...viteArguments]);
  if (app.code !== 0) return app;
  const row = await run([vite, "build", "--config", "vite.windowTabs.config.ts", ...viteArguments.filter((argument) => argument !== "--emptyOutDir")]);
  return { ...row, output: app.output + row.output };
};
const [types, bundle] = memory < 6 * 1024 ** 3
  ? [await run(typeCheck), await bundling()]
  : await Promise.all([run(typeCheck), bundling()]);
process.stdout.write(bundle.output);
const failed = [types, bundle].filter((result) => result.code !== 0);
if (failed.length) {
  report(failed);
  process.exit(1);
}
process.stdout.write(`build: ${buildChecks.length} checks ${((checked - started) / 1000).toFixed(1)}s, type check and bundle ${((Date.now() - checked) / 1000).toFixed(1)}s\n`);
