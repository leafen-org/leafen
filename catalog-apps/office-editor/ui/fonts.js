// The fonts the word processor and the presentations are handed for a file:
// their own lack Hangul, Japanese and Chinese, most scripts of India and
// southeast Asia and the fonts Office files are written in, so a letter drew
// as a box and Calibri as any other face. What a file needs is read from its
// own parts before it opens (file-letters.js), so that only that is waited
// for: the faces that draw the letters it has, of the kind of the fonts it
// names, and those as wide as its fonts. A name alone, or a language marked,
// asks for none of a script's (east-asian.js). Another follows once its person
// writes in another script or sets something in another font. Each is as its
// maker publishes it, only kept compressed, which the server answers unpacked
// (ui/vendor, README.md).
//
// The spreadsheet is handed only the faces as wide as the Office fonts its
// cells name, each with the names it draws (`sheetNames`): its web build has
// no face of its own for them, and drew Times New Roman as any other.
import { bytesOf, zipped } from "./zip-parts.js";
import { cjk, cjkNames, eastAsian, eastAsianWritten, facesOf, hangul, hangulName, inSerif, koreanSans, langsOf, serifNames, two, wants } from "./east-asian.js";
import { hasWords, lettersIn, wordsOf } from "./file-letters.js";

const four = (folder, name) => ["Regular", "Bold", "Italic", "BoldItalic"].map((face) => `${folder}/${name}-${face}.ttf`);

/**
 * The faces as wide, letter for letter, as a font of Office's: lines break
 * where they do in Office. The engines know each by its own name as standing
 * for the other, whose name stays in the file.
 */
const twins = [
  { names: ["calibri", "calibri light", "carlito"], files: four("carlito-1.104", "Carlito") },
  { names: ["cambria", "cambria math", "caladea"], files: four("caladea-1.001", "Caladea") },
  { names: ["arial", "helvetica", "helvetica neue", "liberation sans"], files: four("liberation-2.1.5", "LiberationSans") },
  { names: ["times new roman", "times", "liberation serif"], files: four("liberation-2.1.5", "LiberationSerif") },
  { names: ["courier new", "courier", "liberation mono"], files: four("liberation-2.1.5", "LiberationMono") },
];

/**
 * The other scripts the word processor's and the presentations' own fonts
 * lack, each asked for by its letters: each engine draws such a letter in the
 * face handed for its script (as TrueType, which both take), whatever font
 * its text names, or, where the font's name says its kind, in the face of that
 * kind. Arabic's first face is Urdu's Nastaliq where the file is Urdu, the
 * sans face where it names one, else Naskh, the book face; Thai, Hebrew and
 * Devanagari have a face with serifs beside the plain one for the fonts of
 * that kind a file names.
 */
const scripts = {
  devanagari: { letters: /[\u0900-\u097F\uA8E0-\uA8FF]/u, files: two("noto-sans-devanagari-2.007", "NotoSansDevanagari") },
  devanagariSerif: { letters: /[\u0900-\u097F\uA8E0-\uA8FF]/u, named: /kokila|aparajita/iu, files: two("noto-serif-devanagari-2.006", "NotoSerifDevanagari") },
  thai: { letters: /[\u0E00-\u0E7F]/u, files: two("noto-sans-thai-2.002", "NotoSansThai") },
  thaiSerif: { letters: /[\u0E00-\u0E7F]/u, named: /angsana|eucrosia|jasmineupc|kodchiang|dillenia|norasi|kinnari/iu, files: two("noto-serif-thai-2.002", "NotoSerifThai") },
  urdu: { letters: /[\u0600-\u06FF]/u, named: /nastaliq|jameel|urdu/iu, marked: /^ur\b/iu, arabic: true, files: two("noto-nastaliq-urdu-4.000", "NotoNastaliqUrdu") },
  arabicSans: {
    letters: /[\u0600-\u06FF]/u, named: /tahoma|segoe ui|yekan|iransans|vazir|kufi|b titr|b koodak|b homa|sahel|shabnam|samim/iu, arabic: true,
    files: two("noto-sans-arabic-2.013", "NotoSansArabic"),
  },
  arabic: { letters: /[\u0600-\u06FF\u0750-\u077F\u08A0-\u08FF\uFB50-\uFDFF\uFE70-\uFEFF]/u, arabic: true, files: two("noto-naskh-arabic-2.021", "NotoNaskhArabic") },
  hebrew: { letters: /[\u0590-\u05FF\uFB1D-\uFB4F]/u, files: two("noto-sans-hebrew-3.001", "NotoSansHebrew") },
  hebrewSerif: { letters: /[\u0590-\u05FF\uFB1D-\uFB4F]/u, named: /david|frank ?ruehl|narkisim/iu, files: two("noto-serif-hebrew-2.004", "NotoSerifHebrew") },
  ethiopic: { letters: /[\u1200-\u139F\u2D80-\u2DDF\uAB00-\uAB2F]/u, files: two("noto-sans-ethiopic-2.102", "NotoSansEthiopic") },
  bengali: { letters: /[\u0980-\u09FF]/u, files: two("noto-sans-bengali-3.011", "NotoSansBengali") },
  gujarati: { letters: /[\u0A80-\u0AFF]/u, files: two("noto-sans-gujarati-2.106", "NotoSansGujarati") },
  gurmukhi: { letters: /[\u0A00-\u0A7F]/u, files: two("noto-sans-gurmukhi-2.004", "NotoSansGurmukhi") },
  kannada: { letters: /[\u0C80-\u0CFF]/u, files: two("noto-sans-kannada-2.006", "NotoSansKannada") },
  malayalam: { letters: /[\u0D00-\u0D7F]/u, files: two("noto-sans-malayalam-2.104", "NotoSansMalayalam") },
  tamil: { letters: /[\u0B80-\u0BFF]/u, files: two("noto-sans-tamil-2.004", "NotoSansTamil") },
  telugu: { letters: /[\u0C00-\u0C7F]/u, files: two("noto-sans-telugu-2.005", "NotoSansTelugu") },
  sinhala: { letters: /[\u0D80-\u0DFF]/u, files: two("noto-sans-sinhala-3.000", "NotoSansSinhala") },
  khmer: { letters: /[\u1780-\u17FF\u19E0-\u19FF]/u, files: two("noto-sans-khmer-2.004", "NotoSansKhmer") },
  myanmar: { letters: /[\u1000-\u109F\uA9E0-\uA9FF\uAA60-\uAA7F]/u, files: two("noto-sans-myanmar-2.107", "NotoSansMyanmar") },
};

/**
 * Emoji, in colour, and the signs an engine's own faces lack — ➢, ☒, ♞; in slides ☐ and the frame of a key such as 1️⃣
 * too —, which drew as boxes. Each is asked for by its letters alone: emoji are 2.5 MB of the line, which a file
 * without them doesn't wait for, and the signs' face makes the line it is in taller, which a document none of whose
 * signs it draws keeps as it was. Emoji's goes first: an engine draws what both have in the first.
 */
const emoji = {
  // By their blocks too: a browser older than an emoji doesn't know it for one.
  letters: /\p{Emoji_Presentation}|\uFE0F|[\u{1F300}-\u{1F64F}\u{1F680}-\u{1F6FF}\u{1F7E0}-\u{1F7FF}\u{1F900}-\u{1F9FF}\u{1FA70}-\u{1FAFF}]/u,
  files: ["noto-color-emoji-2.057/Noto-COLRv1.ttf"],
};
const signs = {
  letters: /[\u2604\u2607\u2608\u2612\u2618-\u261B\u2620-\u2623\u2630-\u2637\u2654-\u265F\u2680-\u268F\u2700\u2701\u2703\u2704\u2706-\u2709\u270C-\u2712\u2716\u2719\u271B\u271C\u2722-\u2727\u2729-\u2735\u2737-\u274B\u274D\u274F-\u2751\u2756-\u275A\u2761-\u2763\u2765-\u2775\u2798-\u279B\u279F\u27A0\u27A2-\u27AF\u27B1-\u27BE\u2B00-\u2B04\u2B08-\u2B0D\u2B12-\u2B19\u2B1D-\u2B4F\u2B51-\u2B54\u2B56-\u2BFF]/u,
  slides: /[\u20E3\u2610\u2611\u269E\u269F\u26AC\u2714\u2715\u2717\u2718\u271A\u2736\u2752\u275B-\u2760\u2764\u2794\u279C-\u279E]/u,
  files: ["noto-sans-symbols-2-2.008/NotoSansSymbols2-Regular.ttf"],
};
const picturesOf = (kind, text) => [
  ...(emoji.letters.test(text) ? emoji.files : []),
  ...(signs.letters.test(text) || (kind === "pptx" && signs.slides.test(text)) ? signs.files : []),
];

/** The scripts' fonts Office files are set in, by name: whose files a run set in one wants. */
const scriptNames = [
  { names: /mangal|nirmala|utsaah/iu, files: scripts.devanagari.files },
  { names: /kokila|aparajita/iu, files: scripts.devanagariSerif.files },
  { names: /leelawadee|cordia|browallia|th sarabun/iu, files: scripts.thai.files },
  { names: scripts.thaiSerif.named, files: scripts.thaiSerif.files },
  { names: /simplified arabic|traditional arabic|arabic typesetting|sakkal majalla|naskh|nazanin|b lotus|b zar|b mitra|b badr/iu, files: scripts.arabic.files },
  { names: scripts.arabicSans.named, files: scripts.arabicSans.files },
  { names: /miriam|gisha|aharoni/iu, files: scripts.hebrew.files },
  { names: scripts.hebrewSerif.named, files: scripts.hebrewSerif.files },
  { names: /vrinda|shonar bangla/iu, files: scripts.bengali.files },
  { names: /shruti/iu, files: scripts.gujarati.files },
  { names: /raavi/iu, files: scripts.gurmukhi.files },
  { names: /tunga/iu, files: scripts.kannada.files },
  { names: /kartika/iu, files: scripts.malayalam.files },
  { names: /latha|vijaya/iu, files: scripts.tamil.files },
  { names: /gautami|vani/iu, files: scripts.telugu.files },
  { names: /iskoola pota/iu, files: scripts.sinhala.files },
  { names: /khmer|daunpenh|moolboran/iu, files: scripts.khmer.files },
  { names: /myanmar text/iu, files: scripts.myanmar.files },
  { names: /ebrima|nyala/iu, files: scripts.ethiopic.files },
];

const parts = {
  docx: /^word\/(?:document|styles|header\d*|footer\d*|footnotes|endnotes|theme\/theme\d+)\.xml$/u,
  pptx: /^ppt\/(?:slides|slideLayouts|slideMasters|theme)\/[^/]+\.xml$/u,
  xlsx: /^xl\/(?:styles|drawings\/drawing\d+)\.xml$/u,
};

/**
 * The names a face draws in the spreadsheet: those of the font it is as wide
 * as, and Georgia's beside Times New Roman's, which has no such face and is a
 * serif face as that is.
 */
export function sheetNames(file) {
  const names = twins.find(({ files }) => files.includes(file))?.names ?? [];
  return names.includes("times new roman") ? [...names, "georgia"] : names;
}

/**
 * The faces the spreadsheet draws a workbook's cells and drawings with: the
 * regular face as wide as each font its styles and drawings name. Its bold
 * and italic cells are thickened and slanted from it, Hangul, kana and Chinese
 * characters with the rest: handed a bold face, a bold cell's Hangul, which
 * that face hasn't, came out regular beside its bold Latin letters.
 */
function sheetFiles(xml) {
  const named = new Set();
  for (const { name, text } of xml) {
    const font = name === "xl/styles.xml" ? /<(?:\w+:)?name val="([^"]+)"/gu : /<a:latin typeface="([^"]+)"/gu;
    for (const [, one] of text.matchAll(font)) named.add(one.trim().toLowerCase());
  }
  return twins.filter(({ files }) => sheetNames(files[0]).some((one) => named.has(one))).map(({ files }) => files[0]);
}

/**
 * The files of the fonts as wide as those named, and of the faces of the kinds named that draw some of `letters`: a
 * font's name asks for no face nothing is drawn with.
 */
export function twinsOf(fonts, letters = "") {
  const named = new Set(fonts.map((name) => name.toLowerCase()));
  const wide = twins.filter(({ names }) => names.some((name) => named.has(name))).flatMap(({ files }) => files);
  const drawing = [
    ...cjkNames.filter(({ lang }) => wants(lang, letters)),
    ...scriptNames.filter(({ files }) => Object.values(scripts).some((script) => script.files === files && script.letters.test(letters))),
  ].filter(({ names }) => fonts.some((font) => names.test(font))).flatMap(({ files }) => files);
  return [...new Set([...wide, ...drawing])];
}

/**
 * The faces a screen language's files most often need beside the Latin ones,
 * by the language's code; the third says it is one of the other scripts'.
 */
const languageFaces = [
  // A Japanese or Chinese screen reads the faces with serifs ahead too, which has the server read them from their maker.
  [/^ko\b/iu, hangul.sans], [/^ja\b/iu, facesOf("ja", true)], [/^zh-(?:hant|tw|hk|mo)\b/iu, facesOf("hant", true)], [/^zh\b/iu, facesOf("hans", true)],
  ...[
    [/^(?:ar|fa)\b/iu, scripts.arabic], [/^ur\b/iu, scripts.urdu], [/^he\b/iu, scripts.hebrew], [/^am\b/iu, scripts.ethiopic],
    [/^(?:hi|mr|ne)\b/iu, scripts.devanagari], [/^th\b/iu, scripts.thai], [/^bn\b/iu, scripts.bengali], [/^gu\b/iu, scripts.gujarati],
    [/^pa\b/iu, scripts.gurmukhi], [/^kn\b/iu, scripts.kannada], [/^ml\b/iu, scripts.malayalam], [/^ta\b/iu, scripts.tamil],
    [/^te\b/iu, scripts.telugu], [/^si\b/iu, scripts.sinhala], [/^km\b/iu, scripts.khmer], [/^my\b/iu, scripts.myanmar],
  ].map(([test, { files }]) => [test, files, true]),
];

/**
 * The faces of the other scripts a file's text has, one of Arabic's, and the
 * one its person's language is written in: what they type in it is.
 */
function scriptsOf(text, marks, named, language) {
  const had = Object.values(scripts).filter(({ letters, named: names, marked }) => letters.test(text)
    && (!names || named.some((name) => names.test(name)) || (marked && marks.some((lang) => marked.test(lang)))))
    .filter((face, at, all) => !face.arabic || all.find(({ arabic }) => arabic) === face);
  return [...had.flatMap(({ files }) => files), ...languageFaces.filter(([test, , other]) => other && test.test(language)).flatMap(([, files]) => files)];
}

/** Letters each engine draws in faces of its own: those of the languages of Europe, and the marks written among them. */
const plain = /^[\u0000-\u024F\u0370-\u03FF\u0400-\u045F\u2013-\u2015\u2018-\u201E\u2020-\u2022\u2026\u2030\u2039\u203A\u20AC\u2122]*$/u;

/**
 * The files of the fonts a file is to be drawn with, opened by someone whose screen is in `language`; and with
 * `letters`, those of its text, and `languages`, the codes of those whose fonts it names and those it marks, for what
 * is written in it after (font-files.js).
 */
export async function fontsRead(kind, bytes, language = "") {
  if (!parts[kind]) return { files: [], letters: "", languages: [] };
  let serif = { hangul: { serif: false, both: false }, cjk: { serif: false, both: false } }, named = [], words = { runs: "", all: "" }, marks = [];
  try {
    const zip = await zipped(bytes);
    const decoder = new TextDecoder();
    const names = Object.keys(zip.files).filter((name) => parts[kind].test(name) || hasWords(kind, name));
    const read = await Promise.all(names.map(async (name) => ({ name, text: decoder.decode(await bytesOf(zip, name)) })));
    const xml = read.filter(({ name }) => parts[kind].test(name));
    if (kind === "xlsx") return { files: sheetFiles(xml), letters: "", languages: [] };
    for (const { text: part } of xml) {
      // Not a theme's list of a font for each script there is.
      for (const [, name] of part.matchAll(/(?:w:ascii|w:hAnsi|w:eastAsia|w:cs|<a:(?:latin|ea|cs|sym|buFont) typeface)="([^"]+)"/gu)) named.push(name);
      // The languages its text is marked in: a document's w:lang, a presentation's runs' lang.
      for (const [element] of part.matchAll(/<w:lang\b[^>]*>|<a:(?:rPr|endParaRPr|defRPr)\b[^>]*>/gu)) {
        for (const [, lang] of element.matchAll(/(?:w:val|w:eastAsia|w:bidi|\blang|altLang)="([A-Za-z]{2,3}(?:-[A-Za-z]{2,4})?)"/gu)) marks.push(lang);
      }
    }
    const said = read.filter(({ name }) => hasWords(kind, name)).map(({ text }) => wordsOf(text));
    if (!said.length) throw new Error("no part with words");
    words = { runs: said.map(({ runs }) => runs).join("\n"), all: lettersIn(said.map(({ all }) => all).join("\n")) };
    serif = inSerif(kind, xml);
  } catch {
    // What can't be read here the engine says so of itself; what it reads all the same is most often Korean, as Leafen's files are.
    if (kind !== "xlsx") words.all = "가";
  }
  if (kind === "xlsx") return { files: [], letters: "", languages: [] };
  marks = [...new Set(marks)];
  const files = [...new Set([
    ...eastAsian(kind, words, marks, named, serif, language), ...scriptsOf(words.all, marks, named, language), ...twinsOf(named, words.all), ...picturesOf(kind, words.all),
  ])];
  const codes = { ja: "ja", hant: "zh-Hant", hans: "zh-Hans" };
  const owners = cjkNames.filter(({ names }) => named.some((name) => names.test(name))).map(({ lang }) => codes[lang]);
  return { files: [...files, ...windowFaces(kind, files)], letters: words.all, languages: [...owners, ...marks] };
}
export const fontsFor = async (kind, bytes, language) => (await fontsRead(kind, bytes, language)).files;

/** The plain faces a person writes in whose languages these are, by their codes, where one is Korean, Japanese or Chinese: the first's. */
export const facesWrittenIn = (codes) => langsOf(codes).slice(0, 1).flatMap((lang) => (lang === "ko" ? hangul.sans : cjk[lang]));

/** The scripts some letters are in whose faces go by the fonts' names (twinsOf), told apart by what this says. */
export const kindsOf = (letters) => [...["ja", "hans"].map((lang) => wants(lang, letters)), ...Object.values(scripts).map((script) => script.letters.test(letters))].join();

/**
 * The files, beside those a file was handed (`had`), that draw what is written in it once it is open: an emoji picked,
 * a word in another script. Without them it drew as boxes till the file was opened again. `letters` are those written
 * in it before, and `languages` codes of those its person reads and its own, for whose Chinese characters some are.
 */
export function filesWritten(kind, text, had, { letters = "", languages = [] } = {}) {
  if (!parts[kind] || kind === "xlsx" || plain.test(text)) return [];
  const arabic = [...had].some((file) => /arabic|nastaliq/u.test(file));
  const others = scriptsOf(text, [], [], "").filter((file) => !(arabic && /arabic/u.test(file)));
  const hints = [...(wants("ja", letters) ? ["ja"] : []), ...langsOf(languages)];
  return [...new Set([...others, ...eastAsianWritten(kind, text, had, hints), ...picturesOf(kind, text)])].filter((file) => !had.has(file));
}

/**
 * What the word processor's own windows and comment cards draw Arabic in, beside a file's text in the book face: the
 * plain one, easier read at their size. It has none of its own, and a browser draws each letter alone. After the book
 * face, which the text keeps; beside Urdu's, whose place in the text it would take, it isn't handed.
 */
function windowFaces(kind, files) {
  const has = (face) => files.includes(face.files[0]);
  return kind === "docx" && has(scripts.arabic) && !has(scripts.urdu) ? scripts.arabicSans.files.filter((file) => !files.includes(file)) : [];
}

/**
 * The faces the engines draw a font of this name with, for a page that draws
 * text by the names a file gives its fonts (the light view, light-fonts.js):
 * each face's files, the first that comes drawing it, at its weight and
 * style, and whether it draws East Asian letters. null for a font the
 * engines have no face for in its stead.
 */
export function facesNamed(name) {
  const lower = name.trim().replace(/^["']|["']$/gu, "").toLowerCase();
  const twin = twins.find(({ names }) => names.includes(lower));
  if (twin) return { eastAsian: false, faces: twin.files.map((file, at) => ({ files: [file], weight: at % 2 ? 700 : 400, style: at > 1 ? "italic" : "normal" })) };
  const named = cjkNames.find(({ names }) => names.test(lower))?.files
    ?? (serifNames.test(lower) && (hangulName.test(lower) || /batang|myeongjo|myungjo|gungsuh/iu.test(lower)) ? hangul.serif
      : koreanSans.test(lower) || hangulName.test(lower) ? hangul.sans : null);
  return named ? { eastAsian: true, faces: pairsOf(named) } : null;
}

/** The faces that draw East Asian letters set in no font of their own, as the engines' defaults: Japanese where there is kana, else Korean. */
export const eastAsianFaces = (text) => ({ eastAsian: true, faces: pairsOf(/[\u3040-\u30FF]/u.test(text) ? cjk.ja : hangul.sans) });

/** The letters a face of a script's draws, as a page names them, with the joiners written among them: Arabic's whichever of its faces it is. */
const rangeOf = ({ letters, arabic }) => [...(arabic ? scripts.arabic : { letters }).letters.source.matchAll(/\\u([0-9A-F]{4})-\\u([0-9A-F]{4})/gu)]
  .map(([, from, to]) => `U+${from}-${to}`).concat("U+200C-200D").join(", ");

/**
 * The faces the engines draw the letters of the other scripts in `text` with, for a page that draws it by a file's fonts
 * (the light view, light-fonts.js), one for each script there is in it: of `files`, those the file is handed (fontsFor),
 * the one of the kind the text's own fonts (`names`) are, else the first of its script.
 */
export function scriptFaces(text, names, files) {
  const found = new Map();
  for (const face of Object.values(scripts)) {
    const at = files.indexOf(face.files[0]);
    if (at < 0 || !face.letters.test(text)) continue;
    // The faces of one script begin at the same letter.
    const script = face.letters.source.slice(0, 7), named = Boolean(face.named && names.some((name) => face.named.test(name))), had = found.get(script);
    if (!had || (named && !had.named) || (named === had.named && at < had.at)) found.set(script, { face, at, named });
  }
  return [...found.values()].map(({ face }) => ({ eastAsian: false, faces: pairsOf(face.files), letters: rangeOf(face) }));
}

/** Files of Regular and Bold faces, a kind's first and the plain kind's after it, as faces each drawn by the first of its files that comes. */
const pairsOf = (files) => [400, 700].map((weight) => ({ weight, style: "normal", files: files.filter((file) => /-Bold\./u.test(file) === (weight === 700)) }));

/** The fonts read ahead of a file, where files are chosen: what most in a language need. */
export const fontsAhead = (language) =>
  [...(languageFaces.find(([test]) => test.test(language))?.[1] ?? []), ...twinsOf(["Calibri", "Arial", "Times New Roman"])];
