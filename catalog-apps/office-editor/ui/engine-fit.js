// What the engines carry that Leafen's frame has no use for, or shows
// otherwise than the rest of Leafen, set through their own commands as each
// starts (their web builds are kept as released, ui/vendor):
// - the spreadsheet takes the person's language (it starts in English, its
//   address's language read only in English and Japanese), and the
//   presentations Leafen's dark theme (they start light whatever the address
//   says);
// - the word processor's Zotero tab goes: its commands reach the Zotero
//   desktop app, which a frame in Leafen can't;
// - a document the engines' File › New (or one of its templates) opens beside
//   the page's file has nowhere to be saved in Leafen (the engines' Save
//   hands it over under its own name, which Leafen doesn't save over the
//   page's file): it closes as it opens, before anything is written in it,
//   with a word on where new documents are made (2026-12-09: a new document
//   took typing and its own "saved", then Leafen's "not saved yet" and a
//   notice only at Save).

// The languages the spreadsheet has, by their first part.
const gridLanguages = new Set(["en", "es", "el", "zh", "ja", "ko", "ru", "pt", "de", "cs", "fr", "sr", "pl", "it", "uk", "vi", "nl", "ro", "tr"]);

/** Sets the engine's language, theme and tabs as Leafen's; what an engine refuses stays as it was. */
export async function fitEngine(control, ext, { locale, theme }) {
  const steps = [];
  const language = String(locale ?? "").toLowerCase().split(/[-_]/u)[0];
  if (ext === "xlsx" && gridLanguages.has(language)) steps.push(() => control.execute("app.language.set", { language }));
  if (ext === "pptx" && theme === "dark") steps.push(() => control.execute("view.dark", { on: true }));
  if (ext === "docx") steps.push(() => control.execute("tools.customizeRibbon", { hide: "Zotero" }));
  for (const step of steps) await step().catch(() => undefined);
}

/**
 * Keeps the engine to the page's file: after each press or key on its canvas
 * that may have opened another document, a document other than the one named
 * `name()` that has come to the front is closed unsaved, and `told` says why.
 */
export function keepOneDocument(control, canvas, ext, name, told) {
  let timer = 0, checking = false;
  const ours = (document) => String(document.path ?? document.title ?? "").toLowerCase() === name().toLowerCase();
  const check = async () => {
    if (checking) return;
    checking = true;
    try {
      const { documents = [] } = await control.uiInspect();
      const added = documents.find((document) => document.active !== false && !ours(document));
      if (documents.length < 2 || !added) return;
      if (ext === "docx") await control.execute("file.closeDocument", { id: added.id, force: true });
      else if (ext === "xlsx") await control.execute("file.close", { force: true, document: true });
      else await control.execute("file.close", { force: true });
      told();
    } catch {
      // The engine is busy (a dialog of its own): the next press looks again.
    } finally {
      checking = false;
    }
  };
  const soon = () => {
    clearTimeout(timer);
    timer = setTimeout(() => void check(), 300);
  };
  for (const kind of ["pointerup", "keyup"]) canvas.addEventListener(kind, soon);
}
