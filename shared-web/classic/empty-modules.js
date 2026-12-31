/* global document, fetch, performance, Promise */

// The modules a page starts with of which next to nothing came, by address.
// The scripts that hear a start's files fail take it (app-files-again.js, and
// the documents' web/public/theme-init.js), the build putting it in each
// (shared-web/build/appFiles.mjs withEmptyModules).
//
// A module cut short fails as it is read, in its own name, by its first words
// (shared-web/build/wholeModules.mjs). Cut before they are out it has nothing
// to fail by: an empty file is a module. It is known by its size alone, and
// a browser that says none of a file it had kept (Safari) is asked for it out
// of its own cache, the server asked nothing.
const emptyModules = async () => {
  const FIRST_WORDS = 20;
  const modules = [...document.querySelectorAll("script[type=module][src], link[rel=modulepreload]")].map((element) => element.src || element.href);
  const empty = await Promise.all(modules.map(async (address) => {
    const [came] = performance.getEntriesByName(address, "resource");
    if (!came || came.decodedBodySize >= FIRST_WORDS) return false;
    try {
      const answer = await fetch(address, { cache: "only-if-cached", mode: "same-origin", credentials: "same-origin" });
      return answer.ok && (await answer.blob()).size < FIRST_WORDS;
    } catch {
      return false;
    }
  }));
  return modules.filter((_, at) => empty[at]);
};
