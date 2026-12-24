// The files of a service's build by name, for the device that keeps its screens to open them without the server
// (shared-web/src/offlineKeeping.ts): offline-files.json, its `files` all of them, and `languages` those that hold
// only another language's words, by that language — most of what the screens weigh, and the person reads one.
const LANGUAGE = /\/(?:locales\/([\w-]+)\/|(?:languageWriting|emojiNames)\/([\w-]+)\.json)/u;

/** The language a chunk is the words of; none for one that holds anything else. */
function languageOf(chunk) {
  const each = Object.keys(chunk.modules ?? {}).map((id) => LANGUAGE.exec(id)).map((found) => found && (found[1] ?? found[2]));
  return each.length && each.every((one) => one && one === each[0]) ? each[0] : null;
}

/** `named`, the files beside the assets that the screens open with; `more`, those put there from elsewhere. */
export const offlineFiles = (named, more = []) => ({
  name: "offline-files",
  apply: "build",
  enforce: "post",
  generateBundle: {
    order: "post",
    handler(_, bundle) {
      const files = Object.keys(bundle).filter((name) => name.startsWith("assets/") || named.test(name)).concat(more).sort();
      const languages = {};
      for (const name of files) {
        const language = bundle[name]?.type === "chunk" ? languageOf(bundle[name]) : null;
        if (language) (languages[language] ??= []).push(name);
      }
      this.emitFile({ type: "asset", fileName: "offline-files.json", source: JSON.stringify({ files, languages }) });
    },
  },
});
