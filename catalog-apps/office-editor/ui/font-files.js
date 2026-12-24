// The fonts an engine is handed for a file (fonts.js says which): read from
// ui/vendor, told as they come, and handed over by the engine's own command.
import { linksAhead, readAheadOnce, readThrough, unpacked, vendor } from "./engine-files.js";
import { lettersIn } from "./file-letters.js";
import { waiting } from "./waiting-face.js";
import { facesWrittenIn, filesWritten, fontsRead, kindsOf, sheetNames, twinsOf } from "./fonts.js";

/**
 * A font of ui/vendor, as base64 the engines take one in — written by the browser's own reader, aside from the page's
 * work. One whose reading broke off is read once more past the browser's copy: a browser that keeps what it reads in
 * memory alone (a private window) cuts off a request that shares a copy it couldn't keep — the light view's, which
 * reads the same fonts meanwhile —, and the file's text was drawn in another. The second reading's bytes count as
 * come, not as more to come.
 */
async function encoded(file, counted) {
  const blob = async (count, init) => (await unpacked(file, "font/sfnt", count, init)).blob();
  const bytes = await blob(counted).catch(() => blob(counted && { there: () => undefined, come: counted.come }, { cache: "reload" }));
  const address = await new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result);
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(bytes);
  });
  return { name: file.split("/").at(-1), data: address.slice(address.indexOf(",") + 1) };
}

/** A font of ui/vendor for an engine: the spreadsheet's with the names of the fonts it draws (fonts.js). */
const handed = (kind, file, counted) => encoded(file, counted).then((font) => (kind === "xlsx" ? { ...font, names: sheetNames(file) } : font));

/**
 * The file open in the page: its kind, the fonts' files its engine was handed, the letters it has and those written in
 * it since, the languages its person reads, the screens' first, and with them those the file is in.
 */
let open = null;
const opens = (kind, { files, letters, languages }, language) => {
  const person = [language, ...(navigator.languages ?? [])].filter(Boolean);
  open = { kind, had: new Set(files), failed: new Map(), letters, person, languages: [...person, ...languages] };
  return open;
};

/**
 * Hands an engine files of ui/vendor a file wasn't handed. The regular faces go first, as soon as they are read
 * (`regular` hands them over): what is written is drawn in them while the bold ones still come. One that can't be read
 * leaves its text in another, and is read again as it is next asked for.
 */
async function hand(control, file, files, regular = (give) => give()) {
  for (const one of files) file.had.add(one);
  const bold = (one) => /-Bold(?:Italic)?\./u.test(one);
  const some = async (these) => (await Promise.all(these.map((one) => handed(file.kind, one)
    .catch(() => (file.had.delete(one), file.failed.set(one, Date.now()), null))))).filter(Boolean);
  const fonts = await some(files.filter((one) => !bold(one)));
  await regular(() => addFonts(control, fonts));
  await addFonts(control, await some(files.filter(bold)));
}

/** Hands an engine what draws the fonts its text is set in by now, as wide or of their kind (fonts.js twinsOf). */
async function handNamed(control, file) {
  if (file.kind === "xlsx") return;
  const named = file.kind === "docx" ? (await control.execute("font.missing", {})).missing.map(({ font }) => font) : await control.execute("font.used", {});
  await hand(control, file, twinsOf(named, file.letters).filter((one) => !file.had.has(one)));
}

/**
 * Reads the fonts a file is to be drawn with (fonts.js), which are handed to
 * its engine before it opens, and answers them with `more`: to be called
 * once something may have been set in another font, it hands the engine what
 * draws that one too.
 */
export async function readFonts(kind, bytes, language) {
  const found = await fontsRead(kind, bytes, language), file = opens(kind, found, language);
  const first = await Promise.all(found.files.map((one) => handed(kind, one).catch(() => null)));
  return { first: first.filter(Boolean), more: (control) => handNamed(control, file) };
}

/**
 * `readFonts` that doesn't wait for the fonts: answers as soon as it knows
 * which a file needs, with `all`, which they are once all are read, `soFar`,
 * those read by now (a page that waited long enough opens the file with
 * them, and hands the rest over as `all` comes), `failed`, how many of them
 * couldn't be read (a server that couldn't reach a font's maker has none of
 * it), and `more`. While they are
 * read, `progress` is told the bytes come and the bytes there are, as their
 * answers say them (each kept compressed). `language` is the screen's, whose
 * script a file is handed too.
 */
export async function readFontsAsTheyCome(kind, bytes, progress, language) {
  const found = await fontsRead(kind, bytes, language), file = opens(kind, found, language);
  const got = [];
  let failed = 0;
  const counted = progress && countBytes(progress);
  const all = Promise.all(found.files.map((one) => handed(kind, one, counted).then((font) => (got.push(font), font), () => ((failed += 1), null))))
    .then((fonts) => fonts.filter(Boolean));
  return {
    all,
    soFar: () => [...got],
    failed: () => failed,
    more: (control) => handNamed(control, file),
  };
}

/** How long nothing new is written before the fonts it is set in are asked for, and how long one that couldn't be read is let be, in milliseconds. */
const WRITING_MS = 1200, AGAIN_MS = 10_000;
let later = 0;

/**
 * Hands an engine what draws words written since the file opened, where nothing it was handed does (fonts.js
 * filesWritten): at once a plain face, and once the writing rests, for letters of a script the file had none of, the
 * kind the fonts they are set in are.
 */
export async function drawWritten(control, words) {
  const file = open;
  if (!file) return;
  const files = filesWritten(file.kind, words, file.had, file).filter((one) => !(Date.now() - file.failed.get(one) < AGAIN_MS));
  const fresh = [...lettersIn(words)].filter((letter) => !file.letters.includes(letter)).join("");
  if (fresh) {
    const kinds = kindsOf(file.letters);
    file.letters += fresh;
    if (kindsOf(file.letters) !== kinds) {
      clearTimeout(later);
      later = setTimeout(() => void handNamed(control, file).catch(() => undefined), WRITING_MS);
    }
  }
  if (!files.length) return;
  // Blank till they come, not boxes (waiting-face.js).
  file.wait ??= waiting(control, file.kind, () => drawnAgain(control));
  file.wait.begun();
  await hand(control, file, files, file.wait.over);
}

/** Has the browser read a font's files ahead of their use, kept for it. */
const ahead = (files) => files.forEach((one) => void (linksAhead() ? readAheadOnce : readThrough)(new URL(one, vendor).href));

/** Has the browser read ahead what will draw words about to be written, as an emoji's window opens: nothing is handed over yet. */
export const readForWords = (words) => open && ahead(filesWritten(open.kind, words, open.had, open));

/**
 * Once a file is open: has the face its person may write in read ahead, for it to be drawn at once — that of a Korean,
 * Japanese or Chinese screen where the file is in another's letters, else the regular one of the first of these
 * languages their browser is set to. It isn't handed over: a font handed brings the view back to the caret.
 */
export function readOwnAhead() {
  if (!open || open.kind === "xlsx") return;
  const missing = (codes) => facesWrittenIn(codes).filter((one) => !open.had.has(one));
  const own = missing(open.person.slice(0, 1));
  ahead(own.length ? own : missing(open.person).slice(0, 1));
}

/** Counts what responses bring and how much they say they have, telling `progress` (come, there) as it changes. */
function countBytes(progress) {
  let come = 0, there = 0;
  return {
    there: (bytes) => ((there += bytes), progress(come, there)),
    come: (bytes) => ((come += bytes), progress(come, there)),
  };
}

/**
 * Hands the engine the fonts read: the word processor and the spreadsheet
 * take them as a method of its control channel, the presentations as a
 * command, which the first tells. A font it refuses leaves its text as it was. They are handed over
 * together, in their order: an engine answers as it draws its next frame,
 * however much it was asked.
 */
export async function addFonts(control, [first, ...others]) {
  if (!first) return;
  const asMethod = (font) => control.request("font.add", font);
  const asCommand = (font) => control.execute("font.add", { data: font.data });
  const add = await asMethod(first).then(() => asMethod, () => asCommand(first).then(() => asCommand, () => asCommand));
  await Promise.all(others.map((font) => add(font).catch(() => undefined)));
  if (add === asCommand) await drawnAgain(control).catch(() => undefined);
}

/**
 * Has the presentations draw the slide again in the fonts just handed over: they keep a slide's picture till the slide
 * or its size changes, so what was typed stayed boxes till the next letter. Its size goes off by a hair for one frame —
 * each answer comes with the next one drawn — and is what it was again. Before a file is open there is no slide.
 */
async function drawnAgain(control) {
  const { canvasScale, documents = [], ui } = await control.uiInspect();
  if (!documents.length || !canvasScale || ui?.view !== "normal") return;
  await control.request("ui.set", { zoom: canvasScale * 1.004 });
  await control.request("ui.set", { zoom: ui.zoom ?? null });
}
