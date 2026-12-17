// The fonts the word processor and the presentations are handed for a file:
// their own lack Hangul, Japanese and Chinese, most scripts of India and
// southeast Asia and the fonts Office files are written in, so a letter drew
// as a box and Calibri as any other face. What a file needs is read from its
// own parts before it opens — its letters, the languages it marks and the
// fonts it names —, so that only that is waited for, and another font follows
// once its person has set something in it. Each is as its maker publishes it,
// only kept compressed, which the server answers unpacked (ui/vendor,
// README.md).
//
// The spreadsheet is handed only the faces as wide as the Office fonts its
// cells name, each with the names it draws (`sheetNames`): its web build has
// no face of its own for them, and drew Times New Roman as any other.
import { bytesOf, zipped } from "./zip-parts.js";

const four = (folder, name) => ["Regular", "Bold", "Italic", "BoldItalic"].map((face) => `${folder}/${name}-${face}.ttf`);
const two = (folder, name, format = "ttf") => ["Regular", "Bold"].map((face) => `${folder}/${name}-${face}.${format}`);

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
 * Hangul, and the Chinese characters written among it, in a plain face or in
 * one with serifs. An engine draws text in a Korean font it hasn't in the face
 * of the font's kind it has, where the font's name says the kind, else in the
 * first font handed to it that has the letters: a file gets the face most of
 * its Hangul is set in first, and the other after it where some of its Hangul
 * is set in that.
 */
const hangul = {
  sans: ["noto-sans-kr-2.004/NotoSansKR-Regular.otf", "noto-sans-kr-2.004/NotoSansKR-Bold.otf"],
  serif: ["noto-serif-kr-2.003/NotoSerifKR-Regular.otf", "noto-serif-kr-2.003/NotoSerifKR-Bold.otf"],
};

/**
 * Japanese and Chinese in plain faces, which the package carries, and in faces
 * with serifs, which it doesn't: the server reads those from their maker once,
 * as fetched-fonts.json names them, and keeps them (the user's choice,
 * 2026-12-14). As with Hangul, a file is handed the face most of its Japanese
 * or Chinese is set in first and the other where some is set in that; the
 * plain face draws it too where the server couldn't read the other.
 */
const cjk = {
  ja: two("noto-sans-jp-2.004", "NotoSansJP", "otf"),
  hans: two("noto-sans-sc-2.004", "NotoSansSC", "otf"),
  hant: two("noto-sans-tc-2.004", "NotoSansTC", "otf"),
};
const fetched = (folder, name) => ["Regular", "Bold"].map((face) => `${folder}/${name}-${face}.otf`);
const cjkSerif = {
  ja: fetched("noto-serif-jp-2.003", "NotoSerifJP"),
  hans: fetched("noto-serif-sc-2.003", "NotoSerifSC"),
  hant: fetched("noto-serif-tc-2.003", "NotoSerifTC"),
};
const facesOf = (lang, serif) => (serif ? [...cjkSerif[lang], ...cjk[lang]] : cjk[lang]);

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

/** Office's Japanese and Chinese fonts, by what their names say: their language, and whose files a run set in one wants. */
const cjkNames = [
  { lang: "ja", names: /明朝|mincho/iu, files: facesOf("ja", true) },
  { lang: "ja", names: /ゴシック|游|メイリオ|meiryo|ms p?gothic|yu gothic|hiragino|bizud/iu, files: cjk.ja },
  { lang: "hant", names: /細明|新細明|標楷|mingliu|dfkai|kaiu/iu, files: facesOf("hant", true) },
  { lang: "hant", names: /正黑|jhenghei/iu, files: cjk.hant },
  { lang: "hans", names: /宋体|仿宋|楷体|simsun|nsimsun|fangsong|kaiti/iu, files: facesOf("hans", true) },
  { lang: "hans", names: /黑体|微软雅黑|等线|simhei|yahei|dengxian/iu, files: cjk.hans },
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

/** The Korean, Japanese and Chinese faces with serifs, by what their names say. */
const serifNames = /바탕|명조|궁서|본명조|batang|my(?:e|u)(?:ongjo|ngjo)|gungsuh|noto serif|source han serif|mincho|明朝|simsun|宋|song|細明|mingliu|仿宋|fangsong|楷|kai/iu;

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

const hangulLetters = (text) => (text.match(/[가-힣]/gu) ?? []).length;
const cjkLetters = (text) => (text.match(/[\u3040-\u30FF\u3400-\u4DBF\u4E00-\u9FFF]/gu) ?? []).length;
const attribute = (xml, name) => new RegExp(`\\b${name}="([^"]+)"`, "u").exec(xml)?.[1];

/** What a theme sets body text's Hangul in. */
const themeFace = (xml) => {
  const minor = /<a:minorFont>[\s\S]*?<\/a:minorFont>/u.exec(xml)?.[0] ?? "";
  return /<a:ea typeface="([^"]+)"/u.exec(minor)?.[1] ?? /script="Hang" typeface="([^"]+)"/u.exec(minor)?.[1];
};

/**
 * Whether most of a file's Hangul, and most of its kana and Chinese characters,
 * is in a face with serifs, and whether some is in each kind: each run's
 * letters by the font it names, or where it names none by the file's own — a
 * document's default paragraph style or its defaults, else the theme's.
 */
function inSerif(kind, xml) {
  const theme = themeFace(xml.find(({ name }) => name.includes("/theme/"))?.text ?? "");
  let own = theme;
  if (kind === "docx") {
    const styles = xml.find(({ name }) => name === "word/styles.xml")?.text ?? "";
    const normal = /<w:style\b(?=[^>]*w:type="paragraph")(?=[^>]*w:default="(?:1|true)")[\s\S]*?<\/w:style>/u.exec(styles)?.[0] ?? "";
    const defaults = /<w:rPrDefault>[\s\S]*?<\/w:rPrDefault>/u.exec(styles)?.[0] ?? "";
    own = attribute(normal, "w:eastAsia") ?? attribute(defaults, "w:eastAsia") ?? theme;
  }
  const [run, words, face] = kind === "docx"
    ? [/<w:r[ >][\s\S]*?<\/w:r>/gu, /<w:t[ >][\s\S]*?<\/w:t>/gu, (text) => attribute(text, "w:eastAsia")]
    : [/<a:r>[\s\S]*?<\/a:r>/gu, /<a:t>[\s\S]*?<\/a:t>/gu, (text) => /<a:ea typeface="([^"+][^"]*)"/u.exec(text)?.[1]];
  // Letters with serifs and without: Hangul's, then the kana's and Chinese characters'.
  const tally = { hangul: [0, 0], cjk: [0, 0] };
  for (const { name, text } of xml) {
    if (!/document\.xml$|slides\/slide/u.test(name)) continue;
    for (const [one] of text.matchAll(run)) {
      const said = (one.match(words) ?? []).join("");
      const at = serifNames.test(face(one) ?? own ?? "") ? 0 : 1;
      tally.hangul[at] += hangulLetters(said);
      tally.cjk[at] += cjkLetters(said);
    }
  }
  const kinds = ([serif, sans]) => ({ serif: serif || sans ? serif > sans : serifNames.test(own ?? ""), both: serif > 0 && sans > 0 });
  return { hangul: kinds(tally.hangul), cjk: kinds(tally.cjk) };
}

/** The files of the fonts as wide as those named, and of the faces that draw the scripts of those named. */
export function twinsOf(fonts) {
  const named = new Set(fonts.map((name) => name.toLowerCase()));
  const wide = twins.filter(({ names }) => names.some((name) => named.has(name))).flatMap(({ files }) => files);
  const drawing = [...cjkNames, ...scriptNames].filter(({ names }) => fonts.some((font) => names.test(font))).flatMap(({ files }) => files);
  return [...new Set([...wide, ...drawing])];
}

const count = (text, letters) => (text.match(letters) ?? []).length;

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
 * The East Asian faces a file needs, the one most of its text is in first:
 * Hangul's of its kind (`inSerif`), Japanese where it has kana or marks or
 * names Japanese, Chinese where it has Chinese characters without Hangul or
 * kana, or marks or names Chinese — traditional where it marks Taiwan's, Hong
 * Kong's or Macao's Chinese or names their fonts, and simplified beside it
 * where it names a simplified one too. A file with none of them
 * gets its person's language's, where that is Japanese or Chinese, else
 * Hangul's, as Leafen's files most often are Korean.
 */
function eastAsian(text, marks, named, serif, language) {
  const of = (lang) => cjkNames.filter((one) => one.lang === lang).some(({ names }) => named.some((name) => names.test(name)));
  const hangulCount = count(text, /[가-힣]/gu), kana = count(text, /[\u3040-\u30FF]/gu), han = count(text, /[\u3400-\u4DBF\u4E00-\u9FFF]/gu);
  const none = !hangulCount && !kana && !han && !marks.some((lang) => /^(?:ko|ja|zh)\b/iu.test(lang));
  const own = (test) => none && test.test(language);
  const japanese = kana > 0 || marks.some((lang) => /^ja\b/iu.test(lang)) || of("ja") || own(/^ja\b/iu);
  const traditional = marks.some((lang) => /^zh-(?:tw|hk|mo|hant)\b/iu.test(lang)) || of("hant") || own(/^zh-(?:hant|tw|hk|mo)\b/iu);
  const chinese = traditional || (han > 0 && !hangulCount && !kana) || marks.some((lang) => /^zh\b/iu.test(lang)) || of("hans") || own(/^zh\b/iu);
  const korean = hangulCount > 0 || (!japanese && !chinese);
  // The kind most of it is in first; the other after it where some is in that, or where the first is
  // one the server reads, which might not come.
  const both = (withSerifs, plain, { serif: first, both: also }, read = false) =>
    (first ? [...withSerifs, ...(also || read ? plain : [])] : [...plain, ...(also ? withSerifs : [])]);
  const faces = [];
  if (korean) faces.push({ files: both(hangul.serif, hangul.sans, serif.hangul), weight: hangulCount + 0.5 });
  if (japanese) faces.push({ files: both(cjkSerif.ja, cjk.ja, serif.cjk, true), weight: kana + han / 2 });
  // Simplified beside traditional where the file also names a simplified font.
  for (const lang of [traditional && "hant", (!traditional || of("hans")) && "hans"].filter((lang) => chinese && lang)) {
    faces.push({ files: both(cjkSerif[lang], cjk[lang], serif.cjk, true), weight: (kana ? han / 2 : han) - (lang === "hans" && traditional ? 1 : 0) });
  }
  return faces.sort((a, b) => b.weight - a.weight).flatMap(({ files }) => files);
}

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

/** The files of the fonts a file is to be drawn with, opened by someone whose screen is in `language`. */
export async function fontsFor(kind, bytes, language = "") {
  if (!parts[kind]) return [];
  let serif = { hangul: { serif: false, both: false }, cjk: { serif: false, both: false } }, named = [], text = "", marks = [];
  try {
    const zip = await zipped(bytes);
    const decoder = new TextDecoder();
    const names = Object.keys(zip.files).filter((name) => parts[kind].test(name));
    const xml = await Promise.all(names.map(async (name) => ({ name, text: decoder.decode(await bytesOf(zip, name)) })));
    if (kind === "xlsx") return sheetFiles(xml);
    for (const { text: part } of xml) {
      // Not a theme's list of a font for each script there is.
      for (const [, name] of part.matchAll(/(?:w:ascii|w:hAnsi|w:eastAsia|w:cs|<a:(?:latin|ea|cs|sym|buFont) typeface)="([^"]+)"/gu)) named.push(name);
      // The languages its text is marked in: a document's w:lang, a presentation's runs' lang.
      for (const [element] of part.matchAll(/<w:lang\b[^>]*>|<a:(?:rPr|endParaRPr|defRPr)\b[^>]*>/gu)) {
        for (const [, lang] of element.matchAll(/(?:w:val|w:eastAsia|w:bidi|\blang|altLang)="([A-Za-z]{2,3}(?:-[A-Za-z]{2,4})?)"/gu)) marks.push(lang);
      }
    }
    // The letters of its text, not those of the fonts it names.
    text = xml.flatMap(({ text: part }) => [...part.matchAll(/<[wa]:t(?:\s[^>]*)?>([^<]*)<\//gu)].map(([, letters]) => letters)).join("\n");
    serif = inSerif(kind, xml);
  } catch {
    // What can't be read here the engine says so of itself.
  }
  if (kind === "xlsx") return [];
  marks = [...new Set(marks)];
  const east = eastAsian(text, marks, named, serif, language);
  // A face with serifs the server reads only for a file whose own letters want it, not one that only names its font.
  const read = new Set(Object.values(cjkSerif).flat());
  const twinned = twinsOf(named).filter((file) => !read.has(file) || east.includes(file));
  return [...new Set([...east, ...scriptsOf(text, marks, named, language), ...twinned])];
}

/** Korean fonts without serifs, by what their names say. */
const koreanSans = /고딕|굴림|돋움|맑은|나눔|gothic neo|gulim|dotum|malgun|nanum|noto sans (?:cjk )?kr/iu;
const hangulName = /[가-힣]/u;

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

/** Files of Regular and Bold faces, a kind's first and the plain kind's after it, as faces each drawn by the first of its files that comes. */
const pairsOf = (files) => [400, 700].map((weight) => ({ weight, style: "normal", files: files.filter((file) => /-Bold\./u.test(file) === (weight === 700)) }));

/** The fonts read ahead of a file, where files are chosen: what most in a language need. */
export const fontsAhead = (language) =>
  [...(languageFaces.find(([test]) => test.test(language))?.[1] ?? []), ...twinsOf(["Calibri", "Arial", "Times New Roman"])];
