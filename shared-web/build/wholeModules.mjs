import { readFileSync } from "node:fs";
import { basename } from "node:path";

// A build's modules, each of which reads only whole.
//
// A browser can keep a module cut short and answer with it as the whole file
// ever after (shared-web/src/appFiles.ts). One that ends within a statement
// fails as it is read, naming itself, and is fetched anew by its name. One
// that ends where a statement does was read without a word: the app's own
// stopped there and nothing was drawn, and one that others take from failed
// in the name of whoever asked it for what stood past its end, so the wrong
// file was fetched anew, on every load after (2026-12-31).
//
// So each module gives out at its very start a name it says only at its very
// end. A module that gives out a name it never says is no module — the
// language's own rule, read before any of it runs — so one cut anywhere past
// its first word fails as it is read, in its own name, in every browser.
// Nothing is measured or asked for as a page starts, and what follows such a
// failure is what followed one before.
const FIRST = "export{leafenWhole};";
const LAST = "var leafenWhole=1;";

/** What stands around each module a build writes, once it is written small: an output's options. */
export const wholeModule = { postBanner: FIRST, postFooter: LAST };

/**
 * An app's build, each of its modules reading only whole: those it writes,
 * and one it takes as it is and names by its address (pdf.js's worker,
 * "….mjs?url"). A build's own workers, where they are modules, are told apart
 * (worker.rolldownOptions); one that isn't is a single call, which fails as
 * it is read wherever it is cut.
 */
export function wholeModules() {
  return {
    name: "leafen-whole-modules",
    apply: "build",
    enforce: "pre",
    config: () => ({ build: { rolldownOptions: { output: wholeModule } } }),
    load: {
      filter: { id: /\.mjs\?url$/u },
      handler(id) {
        const file = id.slice(0, -"?url".length);
        const taken = this.emitFile({ type: "asset", name: basename(file), source: `${FIRST}${readFileSync(file, "utf8")}\n${LAST}\n` });
        return `export default import.meta.ROLLUP_FILE_URL_${taken};`;
      },
    },
    // The build puts its list of what a module brings ahead of all of it, last of all.
    generateBundle: {
      order: "post",
      handler(_, bundle) {
        for (const file of Object.values(bundle)) {
          if (file.type !== "chunk" || file.code.startsWith(FIRST)) continue;
          if (!file.code.includes(FIRST)) this.error(`wholeModules: ${file.fileName} came without its mark, so a copy cut short would be read as the whole of it`);
          file.code = FIRST + file.code.replace(FIRST, "");
        }
      },
    },
  };
}
