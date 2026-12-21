// What the engines carry that Leafen's frame has no use for, or shows
// otherwise than the rest of Leafen, set through their own commands as each
// starts (their web builds are kept as released, ui/vendor):
// - the spreadsheet takes the person's language (it starts in English, its
//   address's language read only in English and Japanese), and each of them
//   Leafen's light or dark (the presentations start light whatever the
//   address says, the others as the computer is);
// - the spreadsheet draws numbers, dates and times in the workbook's region,
//   as the office's menus write its formats (office-web sheetLocale.ts): the
//   person's language in the region their browser names it in, else the one
//   it is most spoken in (it starts in en-US's; craft-patches/gridcraft/0023);
// - the word processor's Zotero tab goes: its commands reach the Zotero
//   desktop app, which a frame in Leafen can't;
// - the word processor's Share button at the end of its tabs goes: it opens
//   the engine's own export, where Leafen's sharing is the page's
//   (craft-patches/wordcraft/0005);
// - the presentations say nothing of the fonts a file names that this
//   computer hasn't, as the original draws them in a like font and says
//   nothing (their own notice, from 0.20.0 with craft-patches/deckcraft/0003,
//   is turned off; the word processor's is, engine.ts quietAboutFonts), and
//   their empty notes field says what the original's does in the person's
//   language (craft-patches/deckcraft/0009; English keeps the engine's own,
//   as a new presentation's boxes do, internal/drive/engine_template_prompts.go);
// - the word processor records new comments and tracked changes under the
//   person's name and initials, and the spreadsheet the comments and replies
//   the person writes under their name, which it takes only from the page's
//   address as it starts (nameInAddress, before it starts; each engine's own
//   default names nobody); the presentations take no name;
// - a document the engines' File › New (or one of its templates) opens beside
//   the page's file has nowhere to be saved in Leafen (the engines' Save
//   hands it over under its own name, which Leafen doesn't save over the
//   page's file): it closes as it opens, before anything is written in it,
//   with a word on where new documents are made (2026-12-09: a new document
//   took typing and its own "saved", then Leafen's "not saved yet" and a
//   notice only at Save).

// The languages the spreadsheet has, by their first part.
const gridLanguages = new Set(["en", "es", "el", "zh", "ja", "ko", "ru", "pt", "de", "cs", "fr", "sr", "pl", "it", "uk", "vi", "nl", "ro", "tr"]);
// What the presentations' empty notes field says, by the language's first part.
const notesPrompts = { ko: "발표자 노트를 추가하려면 클릭하세요." };

const localeOf = (tag) => {
  try {
    return new Intl.Locale(tag);
  } catch {
    return null;
  }
};

/**
 * The regions a workbook may be drawn in for a person who speaks `locale`,
 * the first the spreadsheet has wins: the language in the region the browser
 * names it in, then in its own (de-AT, then de-DE).
 */
export function regionsOf(locale, languages = globalThis.navigator?.languages ?? []) {
  const spoken = localeOf(String(locale ?? "")) ?? new Intl.Locale("en");
  const named = languages.map(localeOf).find((one) => one?.language === spoken.language && one.region);
  const regions = [named?.region, spoken.maximize().region].filter(Boolean);
  return [...new Set(regions.map((region) => `${spoken.language}-${region}`))];
}

/** Has the spreadsheet draw in the first of `regions` it has; it stays in en-US's where it has none. */
async function drawIn(control, regions) {
  for (const region of regions) {
    if (await control.execute("app.region", { region }).then(() => true, () => false)) return;
  }
}

/**
 * The person's display name — `author`, as the drive's office screens hand
 * it, or the opened file's `author.name`, as an app's context has it —, ""
 * where there is none.
 */
function personName({ author, file } = {}) {
  return String(author || file?.author?.name || "").trim();
}

/**
 * Sets the engine's language, theme, tabs and author as Leafen's; what an
 * engine refuses stays as it was.
 */
export async function fitEngine(control, ext, { locale, theme, author, file }) {
  const steps = [];
  const language = String(locale ?? "").toLowerCase().split(/[-_]/u)[0];
  const name = personName({ author, file });
  if (ext === "xlsx" && gridLanguages.has(language)) steps.push(() => control.execute("app.language.set", { language }));
  if (ext === "xlsx") steps.push(() => drawIn(control, regionsOf(locale)));
  // Each starts in the computer's light or dark, or as it was last, whatever Leafen's is.
  const appearance = theme === "dark" ? "dark" : "light";
  if (ext === "docx") steps.push(() => control.execute("ui.theme", { value: appearance }));
  if (ext === "xlsx") steps.push(() => control.execute("view.theme", { mode: appearance }));
  if (ext === "pptx" && theme === "dark") steps.push(() => control.execute("view.dark", { on: true }));
  if (ext === "pptx") steps.push(() => control.request("ui.set", { fontNotice: false, ...(notesPrompts[language] ? { notesPrompt: notesPrompts[language] } : {}) }));
  if (ext === "docx") steps.push(() => control.execute("tools.customizeRibbon", { hide: "Zotero" }));
  if (ext === "docx") steps.push(() => control.execute("ui.shareButton", { value: false }));
  if (ext === "docx" && name) steps.push(() => control.execute("file.options", { author: name, initials: initialsOf(name) }));
  for (const step of steps) await step().catch(() => undefined);
}

/**
 * Puts the person's name in the page's address for the spreadsheet, called
 * before the engine starts: the spreadsheet reads there, once as it starts,
 * the name its comment and reply boxes record (no command sets it once it
 * runs). What it returns takes the name out of the address again, once the
 * engine has started, so a copied or reloaded address carries nobody's name.
 */
export function nameInAddress(ext, context) {
  const name = personName(context);
  if (ext !== "xlsx" || !name) return () => undefined;
  const named = new URL(location.href);
  named.searchParams.set("author", name);
  history.replaceState(history.state, "", named);
  return () => {
    const unnamed = new URL(location.href);
    unnamed.searchParams.delete("author");
    history.replaceState(history.state, "", unnamed);
  };
}

/** A name's initials: the first letter of each of its words, up to three, in capitals ("June Lee" JL, "이준" 이). */
export function initialsOf(name) {
  return name.split(/\s+/u).filter(Boolean).slice(0, 3).map((word) => [...word][0]).join("").toUpperCase();
}

/**
 * Keeps the engine to the page's file: after each press or key on its canvas
 * that may have opened another document, a document other than the one named
 * `name()` that has come to the front is closed unsaved, and `told` says why.
 * A copy saved under another name or in another format takes the document's
 * name in the engine with it, and every save after would go to the copy: the
 * page's file is given its own name again, by a save under it. Answers what
 * looks after a command the page runs itself.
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
      if (!added) return;
      if (documents.length < 2) {
        await control.execute(ext === "xlsx" ? "file.saveAs" : "file.save", { path: name() });
        return;
      }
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
  return soon;
}
