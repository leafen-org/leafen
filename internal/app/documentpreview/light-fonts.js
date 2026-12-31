// The light view's text (light.js) in the faces the Office Editor's engines
// draw it with, where the light view is the Office Editor's package's (the
// office's reading and the drive's preview), which has the editor's fonts and
// its fonts.js beside it: fonts.js says which face stands for a font a file
// names — Carlito for Calibri, Caladea for Cambria, Liberation for Arial,
// Times New Roman and Courier New, Noto Serif KR for 바탕, Noto Serif JP for
// ＭＳ 明朝, Noto Sans SC for 微软雅黑 … —, and the page fetches each face the
// text drawn wants, as the engines do, and gives it that font's name. So a
// file's lines break where the editor breaks them — the computer's stand-in
// for Calibri (Helvetica Neue on a Mac) drew it a tenth wider — and its East
// Asian text is in the face of its kind and country, not in the computer's
// Korean sans; the Latin letters of a run in such a font are in Carlito, as
// the engines draw them. A run's East Asian letters go to the face of the East Asian
// font it names, else to the engines' own (Korean's sans, Japanese's where
// there is kana), ahead of the Latin font named before it, which has none of
// them; Hangul set in a font of Japan's or China's, which has none either, to
// the Korean face the engine draws it in. A face that can't be had leaves its text as the computer draws it
// (light.css), one set in a font with serifs in the computer's own such face
// (light-serif.js). The preview's frame hasn't the package beside it: the page
// that frames it names where the package's files are, which it reads them from.
import { ADDED, eastAsianOf, familiesOf } from "./light-serif.js";

// The letters the Latin faces stand for, and the East Asian ones.
const LATIN = "U+0000-052F, U+1E00-1FFF, U+2000-20CF, U+2100-218F, U+2190-22FF, U+FB00-FB06";
const EAST_ASIAN = "U+1100-11FF, U+2E80-2FDF, U+3000-31FF, U+3400-4DBF, U+4E00-9FFF, U+A960-A97F, U+AC00-D7FF, U+F900-FAFF, U+FE30-FE4F, U+FF00-FFEF";
// A deck's East Asian faces, which draw the numbers, marks and spaces of such text too (light-deck-faces.js), are families
// apart from a document's, so that a face's file, megabytes long, is still read into one face for what is drawn.
const MARKS = " Marks";
const WITH_MARKS = `${EAST_ASIAN}, ${LATIN}`;
// Those of the other scripts the engines have faces of their own for: Arabic, Hebrew, India's, southeast Asia's, Ethiopia's.
const otherLetter = /[\u0590-\u10FF\u1200-\u139F\u1780-\u17FF\u19E0-\u19FF\u2D80-\u2DDF\uA8E0-\uA8FF\uA9E0-\uA9FF\uAA60-\uAA7F\uAB00-\uAB2F\uFB1D-\uFDFF\uFE70-\uFEFC]/u;
const eastAsianLetter = /[ᄀ-ᇿ⺀-⿟　-ㇿ㐀-䶿一-鿿ꥠ-꥿가-퟿豈-﫿︰-﹏＀-￯]/u;

// A face's lines, as its own file gives them (its hhea table): how far they reach over the baseline and under it, the
// gap between two, and the em those are counted in. Every weight and slant of a family has the same. With them a
// paragraph has its lines' height before its faces come (linesAhead). One not here — the faces with serifs the server
// reads from their maker — is measured as it comes.
const LINES = {
  Carlito: [1950, 550, 0, 2048], Caladea: [900, 250, 0, 1000],
  NotoSans: [1069, 293, 0, 1000], LiberationSans: [1854, 434, 67, 2048], LiberationSerif: [1825, 443, 87, 2048], LiberationMono: [1705, 615, 0, 2048],
  NotoSansKR: [1160, 288, 0, 1000], NotoSerifKR: [1151, 286, 0, 1000],
  NotoSansJP: [1160, 288, 0, 1000], NotoSansSC: [1160, 288, 0, 1000], NotoSansTC: [1160, 288, 0, 1000],
  NotoNaskhArabic: [1069, 634, 0, 1000], NotoSansArabic: [1374, 738, 0, 1000], NotoNastaliqUrdu: [1904, 596, 0, 1000],
  NotoSansHebrew: [1068, 292, 0, 1000], NotoSerifHebrew: [896, 290, 0, 1000], NotoSansEthiopic: [1069, 293, 0, 1000],
  NotoSansDevanagari: [896, 408, 0, 1000], NotoSerifDevanagari: [930, 625, 0, 1000], NotoSansBengali: [917, 408, 0, 1000],
  NotoSansGujarati: [896, 408, 0, 1000], NotoSansGurmukhi: [896, 408, 0, 1000], NotoSansKannada: [809, 540, 0, 1000],
  NotoSansMalayalam: [864, 383, 0, 1000], NotoSansTamil: [870, 370, 0, 1000], NotoSansTelugu: [869, 483, 0, 1000],
  NotoSansSinhala: [1011, 293, 0, 1000], NotoSansThai: [1061, 450, 0, 1000], NotoSerifThai: [1064, 534, 0, 1000],
  NotoSansKhmer: [1069, 293, 0, 1000], NotoSansMyanmar: [1324, 860, 0, 1000],
};

const latinLetters = /^[\u0000-\u052F\u1E00-\u1FFF\u2000-\u20CF\u2100-\u218F\u2190-\u22FF\uFB00-\uFB06]*$/u; // as LATIN says

let readFile = (address, init) => fetch(address, init);
// Whether a read asked only of the copies this browser keeps (cache "only-if-cached") is answered so: the browser's
// own is, but in a frame with no origin, which may ask for none of them, and the office's page's is; the page around
// such a frame reads whatever it is asked for.
let keptAsked = self.origin !== "null";

/**
 * Has the faces' files read by `read` (address, init) in place of the browser's own request: by the page around a
 * frame with no origin, whose browser keeps them, or by the office's page, which keeps them apart (`kept`: it answers
 * a read asked only of its copies).
 */
export function readFontFilesWith(read, { kept = false } = {}) {
  readFile = read;
  keptAsked = kept;
}

// A file of the package's vendor folder, unpacked where it is kept compressed; null where it can't be had. And what is
// kept of it here, read only of the copies, as a file opens: null where none is.
const files = new Map();
const keptFiles = new Map();
const unpacked = (file, answer) => {
  if (!answer.ok || !answer.body) return null;
  const body = file.endsWith(".gz") ? answer.body.pipeThrough(new DecompressionStream("gzip")) : answer.body;
  return new Response(body).arrayBuffer();
};
function bytesOf(vendor, file, { kept = false } = {}) {
  const address = new URL(file, vendor).href;
  if (files.has(address)) return files.get(address);
  const had = keptFiles.get(address);
  if (kept) {
    if (had) return had;
    const copy = keptAsked
      ? readFile(address, { cache: "only-if-cached", mode: "same-origin" }).then((answer) => unpacked(file, answer)).catch(() => null)
      : Promise.resolve(null);
    keptFiles.set(address, copy);
    return copy;
  }
  const read = () => readFile(address).then((answer) => unpacked(file, answer)).catch(() => null);
  files.set(address, had ? had.then((bytes) => bytes ?? read()) : read());
  return files.get(address);
}

// The faces read for the page, by family, weight, style and letters: each once, loaded, given to it with those of
// the same look (look, below); and how many of them it has been given.
const worn = new Map();
let come = 0;
// How long the faces a text is drawn in wait for one another, to be given to the page together.
const TOGETHER_MS = 5000;
// By its file too: one file's page may have a face with its most used letters alone (fonts.js), and the next one's the whole of it.
const keyOf = (family, face, range) => `${family}|${face.weight}|${face.style}|${range}|${face.files[0]}`;
function wear(vendor, family, face, range) {
  const key = keyOf(family, face, range);
  if (!worn.has(key)) {
    worn.set(key, (async () => {
      for (const file of face.files) {
        const data = await bytesOf(vendor, file);
        if (!data) continue;
        try {
          return await new FontFace(family, data, { weight: String(face.weight), style: face.style, unicodeRange: range }).load();
        } catch {
          // The next file of the face, else the computer's.
        }
      }
      return null;
    })());
  }
  return worn.get(key);
}

/** A face whose file this browser keeps, read from there; null where it keeps none, and the face is read as it comes. */
async function wearKept(vendor, family, face, range) {
  const key = keyOf(family, face, range);
  if (worn.has(key)) return worn.get(key);
  return (await bytesOf(vendor, face.files[0], { kept: true })) ? wear(vendor, family, face, range) : null;
}

/**
 * The family an element's East Asian letters go to, and what it is called on the page: by the face's files, one family
 * whatever font names them (맑은 고딕, Apple SD Gothic Neo …), so that each file is read into one face only.
 */
const stemOf = (file) => /([^/]+)-[^/-]+\.\w+$/u.exec(file)?.[1] ?? file;
const familyOf = (named) => `${ADDED} ${stemOf(named.faces[0]?.files[0] ?? "")}`;
// The files of East Asian faces (fonts.js), which a face of such a family is read from.
const EAST_ASIAN_FILE = /noto-((?:sans|serif)-(?:kr|jp|sc|tc))-/u;
const HANGUL = /[\u1100-\u11FF\u3130-\u318F\uA960-\uA97F\uAC00-\uD7FF]/u;
/** Whether some of a run's letters are Hangul set in a font of Japan's or China's, which has none. */
const hangulElsewhere = (named, text) => HANGUL.test(text) && /noto-(?:sans|serif)-(?:jp|sc|tc)-/u.test(named.faces[0]?.files[0] ?? "");
/** A font of Office's each East Asian face of the editor's stands for (fonts.js), by the face's folder. */
const STAND_FOR = {
  "sans-kr": "맑은 고딕", "serif-kr": "바탕", "sans-jp": "游ゴシック", "serif-jp": "ＭＳ 明朝",
  "sans-sc": "等线", "serif-sc": "宋体", "sans-tc": "微軟正黑體", "serif-tc": "新細明體",
};
/** The face a document's engine draws a run in no font of its own in: the first it is handed (that of most of the file's letters), and for Hangul the first Korean one. */
function firstHanded(fonts, files, text) {
  const folders = files.map((one) => EAST_ASIAN_FILE.exec(one)?.[1]).filter(Boolean);
  const first = HANGUL.test(text) ? folders.find((folder) => folder.endsWith("-kr")) : folders[0];
  return first ? fonts.facesNamed(STAND_FOR[first]) : null;
}
/** The East Asian font text drawn in root names. A document's that names none is in the list of the page it is read on, `page`, whose fonts are none of the document's. */
const ownEastAsian = (fonts, root, families, page) => (documents.has(root) && families.join() === page ? undefined
  : eastAsianOf(families, (family) => fonts.facesNamed(family)?.eastAsian));
/** The families of the page root is in. */
const pageOf = (root) => familiesOf(getComputedStyle(root).fontFamily).join();
const ownText = (element) => [...element.childNodes].filter((node) => node.nodeType === Node.TEXT_NODE).map((node) => node.data).join("");

/**
 * What draws the Latin letters of text set in a font: its own faces, or for an East Asian font those the engines draw
 * them in (fonts.js), which the browser drew in a face of its own where the computer hasn't the font. null for a font
 * the editor has no face for.
 */
function latinOf(fonts, family) {
  const named = fonts.facesNamed(family);
  if (!named) return null;
  return named.eastAsian ? named.latin && { faces: named.latin } : named;
}

/** The face of a font's faces that draws text of this weight and slant: the nearest where it has none such. */
function faceFor(named, bold, italic) {
  const weighs = (face) => (face.weight >= 600) === bold;
  return named.faces.find((face) => weighs(face) && (face.style === "italic") === italic) ?? named.faces.find(weighs) ?? named.faces[0];
}

// The package's fonts.js and the files it hands the editor's engine for the file, for each root text is drawn in.
const tables = new WeakMap();
const handedFiles = new WeakMap();
/** The roots a document is drawn in. */
const documents = new WeakSet();

/** How far a face reaches over and under the baseline on a line of its own height, at an em of `size` pixels, in whole pixels as the browsers have a face's; null for one not known. */
function reachOf(face, size) {
  const known = LINES[/([^/]+)-[^/-]+\.\w+$/u.exec(face?.files[0] ?? "")?.[1]];
  if (!known) return null;
  // The gap is over the letters, as Word has it.
  const [over, under, gap] = known.slice(0, 3).map((units) => (units / known[3]) * size);
  return { over: over + gap, under };
}

/**
 * For text drawn in root in the editor's faces (wearEditorFonts), what a line of it will be drawn in, known before the
 * faces come: given an element with some of its words, and the words a line is measured by, the reach over and under
 * the baseline of the faces that are to come for them, at an em of `size` pixels, and the words left to the computer's
 * own faces, which are measured as they stand (null where the line's first face is to come too). null where it can't
 * be known ahead.
 */
export async function linesAhead(root) {
  const fonts = await tables.get(root);
  if (!fonts?.facesNamed) return () => null;
  // Read of the file only for one with such letters: a page isn't shown till this is known.
  const written = root.textContent, page = pageOf(root), asian = documents.has(root) && eastAsianLetter.test(written);
  const files = asian || (fonts.scriptFaces && otherLetter.test(written)) ? await handedFiles.get(root)?.(fonts) ?? [] : [];
  return (element, words, size) => {
    const style = getComputedStyle(element);
    const families = familiesOf(style.fontFamily).filter((family) => !family.startsWith(ADDED));
    const bold = Number(style.fontWeight) >= 600;
    const latin = families.findIndex((family) => latinOf(fonts, family));
    const others = [...words].filter((letter) => otherLetter.test(letter)).join("");
    const rest = [...words].filter((letter) => !eastAsianLetter.test(letter) && !otherLetter.test(letter)).join("");
    const reaches = [];
    if (others) {
      // Those of a script the file is handed no face for are drawn in the computer's.
      const drawn = fonts.scriptFaces?.(others, families, files) ?? [];
      if (!drawn.length || [...others].some((letter) => !fonts.scriptFaces(letter, families, files).length)) return null;
      reaches.push(...drawn.map((named) => reachOf(faceFor(named, bold, false), size)));
    }
    if (eastAsianLetter.test(words)) {
      // Only a run with such letters of its own has them in the editor's face.
      const text = ownText(element);
      if (!eastAsianLetter.test(text)) return null;
      const own = ownEastAsian(fonts, root, families, page);
      const named = own ? fonts.facesNamed(own) : (asian && firstHanded(fonts, files, text)) || fonts.eastAsianFaces(text);
      if (hangulElsewhere(named, text)) return null;
      reaches.push(reachOf(faceFor(named, bold, false), size));
    }
    // A face of the computer's before it would come first; and letters it hasn't are drawn in faces nobody knows.
    if (latin > 0 || (latin === 0 && !latinLetters.test(rest))) return null;
    if (latin === 0) reaches.push(reachOf(faceFor(latinOf(fonts, families[0]), bold, style.fontStyle !== "normal"), size));
    if (reaches.includes(null)) return null;
    return { reaches, left: latin === 0 ? null : rest };
  };
}

/**
 * Gives the text drawn in root, and what is drawn in it later (a deck's
 * slides as they come near), the editor's faces: the package's beside this
 * file, or at `base`, the address of its files. `drawn` is called each time
 * text that was drawn in other faces is drawn in them. `file` (its kind and
 * bytes) has the faces it is drawn in that this browser keeps read from there
 * at once, for the text to wear before it is shown (wearKeptFirst).
 */
export function wearEditorFonts(root, base = new URL("./", import.meta.url).href, drawn = () => undefined, file = null) {
  const table = import(new URL("fonts.js", base).href).catch(() => null);
  tables.set(root, table);
  const vendor = new URL("vendor/", base);
  // The fonts the editor hands its engine for the file, read of it once.
  let handed = null;
  const filesHanded = (fonts) => (handed ??= Promise.resolve(file && fonts.fontsFor?.(file.kind, file.bytes, document.documentElement.lang || navigator.language))
    .then((files) => files || []).catch(() => []));
  handedFiles.set(root, filesHanded);
  if (file?.kind === "docx") documents.add(root);
  // The faces the file is drawn in, as the editor reads them, from what this browser keeps: read, and the East Asian
  // ones (megabytes each) made faces, while the file is drawn.
  if (file && keptAsked) {
    const [marks, range] = file.kind === "pptx" ? [MARKS, WITH_MARKS] : ["", EAST_ASIAN];
    void table.then((fonts) => fonts && filesHanded(fonts)).then((named) => named?.forEach((one) => {
      const kept = bytesOf(vendor, one, { kept: true });
      if (!EAST_ASIAN_FILE.test(one)) return;
      const face = { weight: /-Bold\./u.test(one) ? 700 : 400, style: "normal", files: [one] };
      void kept.then((bytes) => bytes && wear(vendor, `${ADDED} ${stemOf(one)}${marks}`, face, range));
    })).catch(() => undefined);
  }
  // The faces there were when the text was last measured: another's document may have asked for those still to come.
  let had = come;
  // `kept`: only the faces this browser keeps, which are read at once; the others are left to come.
  const look = async ({ kept = false } = {}) => {
    const fonts = await table;
    if (!fonts?.facesNamed) return;
    const put = kept ? wearKept : wear;
    const wanted = new Map(); // the faces read, by family
    // Of a face the file is handed with its most used letters alone (fonts.js), those, and the whole of it where they can't be had.
    const files = fonts.filesRead && await filesHanded(fonts);
    const read = (face) => (files ? { ...face, files: fonts.filesRead(face.files, files) } : face);
    const want = (family, face, range) => {
      const faces = wanted.get(family) ?? wanted.set(family, new Set()).get(family);
      faces.add(put(vendor, family, read(face), range));
    };
    let changed = false; // whether text goes to another family
    const page = pageOf(root);
    for (const element of root.querySelectorAll("*")) {
      const text = ownText(element);
      // A deck's East Asian text is in its face with its numbers, marks and spaces (light-deck-faces.js).
      const marks = element.dataset.marks !== undefined;
      if (!text.trim() && !marks) continue;
      const style = getComputedStyle(element);
      const families = familiesOf(style.fontFamily).filter((family) => !family.startsWith(ADDED));
      const bold = Number(style.fontWeight) >= 600;
      const italic = style.fontStyle !== "normal";
      const latin = families.find((family) => latinOf(fonts, family));
      if (latin) want(latin, faceFor(latinOf(fonts, latin), bold, italic), LATIN);
      // The letters of another script go to the face the engines have for it, ahead of the fonts named, which have none of them.
      if (otherLetter.test(text) && fonts.scriptFaces) {
        const scripts = fonts.scriptFaces(text, families, await filesHanded(fonts));
        for (const named of scripts) want(familyOf(named), faceFor(named, bold, false), named.letters);
        if (scripts.length && !element.dataset.scripts) {
          element.dataset.scripts = "1";
          element.style.fontFamily = `${scripts.map((named) => `"${familyOf(named)}"`).join(", ")}, ${style.fontFamily}`;
          changed = true;
        }
      }
      if (!marks && !eastAsianLetter.test(text)) continue;
      const own = ownEastAsian(fonts, root, families, page);
      const handed = async () => (file?.kind === "docx" ? firstHanded(fonts, await filesHanded(fonts), text) : null);
      let named = own ? fonts.facesNamed(own) : await handed() ?? fonts.eastAsianFaces(text);
      // A document's engine draws it in the first Korean face it is handed; a deck's in the plain one.
      if (hangulElsewhere(named, text)) named = await handed() ?? fonts.facesNamed("맑은 고딕") ?? named;
      const family = element.dataset.eastAsian ?? `${familyOf(named)}${marks ? MARKS : ""}`;
      want(family, faceFor(named, bold, false), marks ? WITH_MARKS : EAST_ASIAN);
      if (element.dataset.eastAsian) continue;
      element.dataset.eastAsian = family;
      element.style.fontFamily = `"${family}", ${style.fontFamily}`;
      changed = true;
    }
    const give = (faces) => {
      for (const face of faces) if (face && !document.fonts.has(face)) (document.fonts.add(face), (come += 1));
      if (!changed && had === come) return;
      changed = false;
      had = come;
      drawn();
    };
    // Given to the page together, for its text to change once: and a family's always, as its bold face given before its
    // regular one drew its regular text bold till that came, and the regular one alone drew its bold text thickened.
    const families = [...wanted.values()].map((faces) => Promise.all(faces));
    const all = Promise.all(families).then((faces) => faces.flat());
    if (kept) return give(await all);
    const soon = await Promise.race([all, new Promise((done) => window.setTimeout(done, TOGETHER_MS))]);
    if (soon) return give(soon);
    // Some take longer — a slow line, or a face the server reads from its maker first, which may never come: those here
    // are given now, and each family after as it comes.
    const ready = [];
    let giving = 0;
    await Promise.all(families.map(async (faces) => {
      ready.push(...await faces);
      window.clearTimeout(giving);
      giving = window.setTimeout(() => give(ready.splice(0)), 100);
    }));
  };
  keptLooks.set(root, () => look({ kept: true }));
  allLooks.set(root, look);
  let later = 0;
  new MutationObserver(() => {
    window.clearTimeout(later);
    later = window.setTimeout(() => void look(), 200);
  }).observe(root, { childList: true, subtree: true });
  return look();
}

const keptLooks = new WeakMap();
const allLooks = new WeakMap();

/** Waits till the text drawn in root now (wearEditorFonts) wears the editor's faces, those still to come too. */
export const wearAll = (root) => allLooks.get(root)?.() ?? Promise.resolve();

/**
 * Has the text drawn in root (wearEditorFonts) wear the editor's faces this browser keeps before it is shown, read
 * from there: shown first in the computer's own faces, it changed to them a moment later, and the editor's page in
 * the same faces took its place after. Faces still to come over the line aren't waited for — the text shows in the
 * computer's own till they come —, nor kept ones longer than `within` ms.
 */
export function wearKeptFirst(root, within = 1000) {
  const look = keptLooks.get(root);
  if (!look) return Promise.resolve();
  let timer = 0;
  return Promise.race([look().catch(() => undefined), new Promise((done) => (timer = window.setTimeout(done, within)))])
    .finally(() => window.clearTimeout(timer));
}
