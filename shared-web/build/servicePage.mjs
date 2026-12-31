// What every service's page begins with, put in by its build (the services'
// vite configurations), so a new service has it by taking this one piece:
//
// - its look: light or dark, its colors' set and its language, set before
//   anything of it is drawn (shared-web/classic/first-look.js), in the page
//   itself — the server lets a page's own script run by its hash
//   (internal/webscreens) — as a file asked for would come a round trip
//   later;
// - its ground (ground.mjs), drawn as soon as the page has come, with its
//   style sheets asked for at once but waited for only by what they style:
//   at the head they held the whole page back, and a browser that had none
//   of the service's files yet stayed on its own blank ground for as long as
//   they took, half a second to a second and a half on a NAS;
// - its build files kept whole in a browser (appFiles.mjs), each of its
//   modules reading only whole (wholeModules.mjs);
// - its hover styles where a pointer hovers alone (hoverOnHoverDevices.mjs).
import { readFileSync } from "node:fs";
import { appFilesAgain, inPage } from "./appFiles.mjs";
import { groundOf } from "./ground.mjs";
import { hoverOnHoverDevices } from "./hoverOnHoverDevices.mjs";
import { wholeModules } from "./wholeModules.mjs";

const read = (path) => readFileSync(new URL(path, import.meta.url), "utf8");
const LOOK_PLACE = "/*__LEAFEN_LOOK__*/ {}";
const LANGUAGES_PLACE = "/*__LEAFEN_LANGUAGES__*/ []";
const CHARSET = /[ \t]*<meta charset=[^>]*>\n?/iu;
const SHEETS = /[ \t]*<link rel="stylesheet"[^>]*>\n?/gu;

// Blank while the server is asked how the person reads (first-look.js): nothing of the page shows, on the ground the
// browser itself puts under a page — for the device's light or dark, as it does before any of a page has come, or for
// the page's own where that much is known and only its colors are asked for.
const ASKED = 'html[data-look]{color-scheme:light dark!important;background:Canvas!important}html[data-look="asked-dark"]{color-scheme:dark!important}html[data-look="asked-light"]{color-scheme:light!important}html[data-look] body{opacity:0!important}';

/**
 * What a service's page looks like by: where the choice is kept and how the
 * page is marked.
 *
 * @typedef {object} ServiceLook
 * @property {string} kept The browser's name for "light", "dark" or "system" as the person chose it; "{user}" in it is the signed-in account, where each has its own.
 * @property {"theme" | "mode"} [mark] The root's data- attribute its styles go by; "theme" unless said.
 * @property {string} [ask] Where the server says the choice, for one this browser hasn't kept yet.
 * @property {string} [answer] The choice's name in that answer.
 * @property {"light" | "dark" | "system"} [signedOut] The look with no one signed in, where what is kept is an account's; the device's unless said.
 * @property {string} [lightAt] The addresses that are light whoever reads them, as a pattern of their path.
 * @property {{ kept: string, among?: string[], other: string, ask?: string, answer?: string, also?: { answer: string, kept: string, when: string } }} [palette] Its colors' set (data-palette): where a chosen one is kept, those there are, and the one drawn otherwise; where the server says the choice, as for the look, "" for none; and what the answer brings beside it, kept where the service's code reads it (asked for again when the one chosen is "when" and it isn't kept).
 */

/** The look of Leafen's pages in this browser (web/src/lib/theme.ts), which a service without a choice of its own follows. */
const PAGES_LOOK = { kept: "leafen:theme" };

/** The script as the page holds it: its words for whoever reads the source left out. */
function firstLookScript(look) {
  const { enums } = JSON.parse(read("../../contracts/auth-wire.json"));
  const languages = enums.find(({ tsName }) => tsName === "AccountLanguagePreference").values
    .filter(({ value, hidden }) => value !== "system" && hidden !== true).map(({ value }) => value);
  return inPage(read("../classic/first-look.js"), { [LOOK_PLACE]: JSON.stringify(look), [LANGUAGES_PLACE]: JSON.stringify(languages) });
}

function firstLook(look) {
  return {
    name: "leafen-first-look",
    transformIndexHtml: {
      order: "post",
      // Ahead of everything that the page waits for, its letters' code alone before it.
      handler(html) {
        const charset = CHARSET.exec(html)?.[0] ?? "";
        const parts = `${charset.trim()}\n<script>${firstLookScript(look)}</script>\n<style>${ASKED}</style>\n`;
        return html.replace(charset, "").replace(/<head>\s*/iu, () => `<head>\n${parts}`);
      },
    },
  };
}

/**
 * The page on its ground before its style sheets are here: the ground's rules
 * at its head, and the sheets at the start of its body, where a browser draws
 * what stands before them while it waits — the ground, as nothing else does —
 * and runs none of the page's code and draws none of what follows until they
 * have come: nothing is ever seen without its styles.
 */
function groundFirst(sheets) {
  return {
    name: "leafen-ground-first",
    apply: "build",
    transformIndexHtml: {
      order: "post",
      handler(html) {
        const links = (html.match(SHEETS) ?? []).map((link) => link.trim()).join("\n");
        if (!links || !/<body[^>]*>/u.test(html)) throw new Error("servicePage: the page has no style sheet or no body to put it in");
        return html.replace(SHEETS, "").replace(/<\/head>/u, () => `<style>${groundOf(sheets)}</style>\n</head>`).replace(/<body[^>]*>/u, (body) => `${body}\n${links}`);
      },
    },
  };
}

/** Its style sheets: what a pointer's resting shows waits for no finger's tap (shared-web/src/fingerTaps.ts). */
const hovering = { name: "leafen-hover", config: () => ({ css: { postcss: { plugins: [hoverOnHoverDevices({ tapped: true })] } } }) };

/**
 * A service's page: `look` is what it looks by, the pages' look where it
 * has no choice of its own; `ground` the paths of its style sheets that say
 * the page's own background and the colors in it, in the order it takes them;
 * `drawn` as appFilesAgain takes it.
 *
 * @param {{ look?: ServiceLook, ground: string[], drawn?: string }} service
 */
export function servicePage({ look = PAGES_LOOK, ground, drawn }) {
  return [wholeModules(), appFilesAgain({ drawn }), firstLook(look), groundFirst(ground), hovering];
}
