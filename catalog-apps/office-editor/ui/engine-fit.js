// What the engines carry that Leafen's frame has no use for, or shows
// otherwise than the rest of Leafen, set through their own commands as each
// starts (their web builds are kept as released, ui/vendor):
// - the spreadsheet takes the person's language (it starts in English, its
//   address's language read only in English and Japanese), and each of them
//   Leafen's light or dark (the presentations start light whatever the
//   address says, the others as the computer is);
// - the spreadsheet has a workbook in a region, as the office's menus write its
//   formats (office-web sheetLocale.ts): in the locale the drive keeps with
//   the file (`region`), its own, it is drawn, typed in and worked out,
//   whoever opens it — where the spreadsheet hasn't that region, in the one of
//   its own of the same language that writes numbers, days and hours most alike
//   (Belgium's French as France's). One that has none is drawn and typed in as the
//   person's language has it, in the region their browser names it in, else the
//   one it is most spoken in (it starts in en-US's; craft-patches/gridcraft/0023),
//   and worked out in en-US's, as before workbooks had one: its values are the
//   same whoever opens it. Both again as they change while it runs (fitLanguage);
// - the word processor's Citations tab goes: its commands reach the Zotero
//   desktop app, which a frame in Leafen can't;
// - the word processor's Share button at the end of its tabs goes: it opens
//   the engine's own export, where Leafen's sharing is the page's
//   (craft-patches/wordcraft/0005);
// - the presentations say nothing of the fonts a file names that this
//   computer hasn't, and draw them in a like font (their own notice, from
//   0.20.0 with craft-patches/deckcraft/0003, is turned off; the word
//   processor's is, engine.ts quietAboutFonts), their empty notes field says
//   what it is for in the person's language (craft-patches/deckcraft/0009;
//   English keeps the engine's own, as a new presentation's boxes do,
//   internal/drive/engine_template_prompts.go), and their windows, task panes
//   and right-button menus speak the person's language where the presentations
//   keep its words (craft-patches/deckcraft/0012);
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
 * The regions of a person who speaks `locale`: the language in the region the
 * browser names it in, then in its own (de-AT, then de-DE). A workbook that
 * keeps no locale is drawn in the first the spreadsheet has.
 */
export function regionsOf(locale, languages = globalThis.navigator?.languages ?? []) {
  const spoken = localeOf(String(locale ?? "")) ?? new Intl.Locale("en");
  const named = languages.map(localeOf).find((one) => one?.language === spoken.language && one.region);
  const regions = [named?.region, spoken.maximize().region].filter(Boolean);
  return [...new Set(regions.map((region) => `${spoken.language}-${region}`))];
}

// What a region writes a number, a day (in what order, and in figures) and an hour as, by the browser's own data:
// what regions are found alike by.
const sampled = Date.UTC(2008, 8, 26, 15, 59);
function samplesOf(tag) {
  try {
    const day = (options) => new Intl.DateTimeFormat(tag, { ...options, timeZone: "UTC" });
    const order = day({ dateStyle: "short" }).formatToParts(sampled).map(({ type }) => type[0]).filter((type) => "ymd".includes(type)).join("");
    return [new Intl.NumberFormat(tag).format(1234567.891), order, day({ year: "numeric", month: "2-digit", day: "2-digit" }).format(sampled),
      day({ timeStyle: "medium" }).format(sampled)];
  } catch {
    return [];
  }
}

/**
 * Of the regions the spreadsheet has (`available`), the one to draw a workbook of `wanted` in: that region, else the
 * one of its language that writes numbers, days and hours most like it, the region the language is most spoken in
 * first among those alike; null where the spreadsheet has none of its language.
 */
export function closestRegion(wanted, available) {
  const locale = localeOf(String(wanted ?? ""));
  if (!locale) return null;
  const exact = locale.region && `${locale.language}-${locale.region}`;
  if (available.includes(exact)) return exact;
  const { region: homeRegion, script } = locale.maximize();
  const home = `${locale.language}-${homeRegion}`;
  const same = available.filter((region) => region.split("-")[0] === locale.language).sort((one, other) => (other === home) - (one === home));
  // Written in the same letters, where one is (Singapore's Chinese as China's, not Taiwan's).
  const lettered = same.filter((region) => localeOf(region)?.maximize().script === script);
  const own = samplesOf(exact || home);
  const score = (region) => samplesOf(region).filter((said, at) => said === own[at]).length;
  return (lettered.length ? lettered : same).reduce((best, region) => (best === null || score(region) > score(best) ? region : best), null);
}

const regionsHeld = async (control) => {
  const { available } = (await control.execute("app.region", {}).catch(() => null)) ?? {};
  return Array.isArray(available) ? available : [];
};
/** A workbook's own locale as the spreadsheet takes it: the region of its own to have it in, en-US's where it has none of its language, and the locale's name. */
const ownRegion = (locale, available) => ({ region: closestRegion(locale, available) ?? "en-US", locale });

/** Gives the open workbook the locale `tag` for its own: it is drawn, typed in and worked out in it from then on, one step to undo. */
export async function giveLocale(control, tag) {
  await control.execute("file.region", ownRegion(tag, await regionsHeld(control)));
}

/** The open workbook's own locale, "" where it has none. */
export async function ownLocaleOf(control) {
  return (await control.execute("app.region", {}))?.own ?? "";
}

/**
 * The regions a workbook without a locale of its own is drawn and typed in, by the language of whoever has it open: the
 * ones the spreadsheet had when such workbooks were made. Those it learnt since are for workbooks given them, so that
 * what is typed in an older one is read as it always was.
 */
const SPOKEN = ["en-US", "en-GB", "en-IN", "en-CH", "es-ES", "de-DE", "de-CH", "fr-FR", "fr-CH", "it-IT", "it-CH", "nl-NL", "pt-BR", "pt-PT",
  "ru-RU", "cs-CZ", "ja-JP", "ko-KR", "zh-CN", "zh-TW"];

/**
 * Sets the word processor's language, which its windows are in — by itself it goes by the browser's —, and the
 * spreadsheet's with its regions: the person's, by `locale`, their language, for a workbook that has none of its own,
 * and `region`, the locale of its own the workbook opened next has, if any — as it starts, and again as either changes.
 */
export async function fitLanguage(control, ext, { locale, region }) {
  const tag = String(locale ?? "").toLowerCase().replace(/_/gu, "-"), [language] = tag.split("-");
  if (ext === "docx") {
    // One it has no words for is English, not the browser's language.
    const { available = [] } = (await control.execute("ui.language", {}).catch(() => undefined)) ?? {};
    const written = language === "zh" ? (/-(?:hant|tw|hk|mo)\b/u.test(tag) ? "zh-hant" : "zh-hans") : tag;
    const value = [written, language, "en"].find((one) => available.some(({ code }) => code.toLowerCase() === one));
    if (value) await control.execute("ui.language", { value }).catch(() => undefined);
  }
  if (ext !== "xlsx") return;
  if (gridLanguages.has(language)) await control.execute("app.language.set", { language }).catch(() => undefined);
  const available = await regionsHeld(control);
  if (!available.length) return;
  const spoken = regionsOf(locale).find((one) => SPOKEN.includes(one) && available.includes(one)) ?? "en-US";
  await control.execute("app.region", { region: spoken, own: region ? ownRegion(region, available) : null }).catch(() => undefined);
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
export async function fitEngine(control, ext, { locale, theme, author, file, region }) {
  const steps = [];
  const language = String(locale ?? "").toLowerCase().split(/[-_]/u)[0];
  const name = personName({ author, file });
  steps.push(() => fitLanguage(control, ext, { locale, region }));
  // Each starts in the computer's light or dark, or as it was last, whatever Leafen's is.
  const appearance = theme === "dark" ? "dark" : "light";
  if (ext === "docx") steps.push(() => control.execute("ui.theme", { value: appearance }));
  if (ext === "xlsx") steps.push(() => control.execute("view.theme", { mode: appearance }));
  if (ext === "pptx" && theme === "dark") steps.push(() => control.execute("view.dark", { on: true }));
  if (ext === "pptx") steps.push(() => control.request("ui.set", { fontNotice: false, language, ...(notesPrompts[language] ? { notesPrompt: notesPrompts[language] } : {}) }));
  if (ext === "docx") steps.push(() => control.execute("tools.customizeRibbon", { hide: "Citations" }));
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
