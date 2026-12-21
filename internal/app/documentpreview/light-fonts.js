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
// Korean sans. A run's East Asian letters go to the face of the East Asian
// font it names, else to the engines' own (Korean's sans, Japanese's where
// there is kana), ahead of the Latin font named before it, which has none of
// them. A face that can't be had leaves its text as the computer draws it
// (light.css). The preview's frame hasn't the package beside it: the page that
// frames it names where the package's files are, which it reads them from.

// The letters the Latin faces stand for, and the East Asian ones.
const LATIN = "U+0000-052F, U+1E00-1FFF, U+2000-20CF, U+2100-218F, U+2190-22FF, U+FB00-FB06";
const EAST_ASIAN = "U+1100-11FF, U+2E80-2FDF, U+3000-31FF, U+3400-4DBF, U+4E00-9FFF, U+A960-A97F, U+AC00-D7FF, U+F900-FAFF, U+FE30-FE4F, U+FF00-FFEF";
const eastAsianLetter = /[ᄀ-ᇿ⺀-⿟　-ㇿ㐀-䶿一-鿿ꥠ-꥿가-퟿豈-﫿︰-﹏＀-￯]/u;

// A face's lines, as its own file gives them (its hhea table): how far they reach over the baseline and under it, the
// gap between two, and the em those are counted in. Every weight and slant of a family has the same. With them a
// paragraph has its lines' height before its faces come (linesAhead). One not here — the faces with serifs the server
// reads from their maker — is measured as it comes.
const LINES = {
  Carlito: [1950, 550, 0, 2048], Caladea: [900, 250, 0, 1000],
  LiberationSans: [1854, 434, 67, 2048], LiberationSerif: [1825, 443, 87, 2048], LiberationMono: [1705, 615, 0, 2048],
  NotoSansKR: [1160, 288, 0, 1000], NotoSerifKR: [1151, 286, 0, 1000],
  NotoSansJP: [1160, 288, 0, 1000], NotoSansSC: [1160, 288, 0, 1000], NotoSansTC: [1160, 288, 0, 1000],
};

const latinLetters = /^[\u0000-\u052F\u1E00-\u1FFF\u2000-\u20CF\u2100-\u218F\u2190-\u22FF\uFB00-\uFB06]*$/u; // as LATIN says

let readFile = (address) => fetch(address);

/** Has the faces' files read by `read` (address) in place of the browser's own request: by the page around a frame with no origin, whose browser keeps them. */
export function readFontFilesWith(read) {
  readFile = read;
}

// A file of the package's vendor folder, unpacked where it is kept compressed; null where it can't be had.
const files = new Map();
function bytesOf(vendor, file) {
  const address = new URL(file, vendor).href;
  if (!files.has(address)) {
    files.set(address, readFile(address).then((answer) => {
      if (!answer.ok || !answer.body) return null;
      const body = file.endsWith(".gz") ? answer.body.pipeThrough(new DecompressionStream("gzip")) : answer.body;
      return new Response(body).arrayBuffer();
    }).catch(() => null));
  }
  return files.get(address);
}

// The faces given to the page, by family, weight, style and letters: each once; and how many of them have come.
const worn = new Map();
let come = 0;
function wear(vendor, family, face, range) {
  const key = `${family}|${face.weight}|${face.style}|${range}`;
  if (worn.has(key)) return;
  worn.set(key, (async () => {
    for (const file of face.files) {
      const data = await bytesOf(vendor, file);
      if (!data) continue;
      try {
        const font = new FontFace(family, data, { weight: String(face.weight), style: face.style, unicodeRange: range });
        document.fonts.add(await font.load());
        come += 1;
        return;
      } catch {
        // The next file of the face, else the computer's.
      }
    }
  })());
}

const familiesOf = (list) => list.split(",").map((family) => family.trim().replace(/^["']|["']$/gu, "")).filter(Boolean);
/** The family an element's East Asian letters go to, and what it is called on the page. */
const WORN = "Leafen East Asian";
const ownText = (element) => [...element.childNodes].filter((node) => node.nodeType === Node.TEXT_NODE).map((node) => node.data).join("");

/** The face of a font's faces that draws text of this weight and slant: the nearest where it has none such. */
function faceFor(named, bold, italic) {
  const weighs = (face) => (face.weight >= 600) === bold;
  return named.faces.find((face) => weighs(face) && (face.style === "italic") === italic) ?? named.faces.find(weighs) ?? named.faces[0];
}

const tables = new WeakMap();

/** How far a face reaches over and under the baseline on a line of its own height, at an em of `size` pixels, in whole pixels as the browsers have a face's; null for one not known. */
function reachOf(face, size) {
  const known = LINES[/([^/]+)-[^/-]+\.\w+$/u.exec(face?.files[0] ?? "")?.[1]];
  if (!known) return null;
  const [over, under, gap] = known.slice(0, 3).map((units) => Math.round((units / known[3]) * size));
  const half = Math.floor(gap / 2);
  return { over: over + gap - half, under: under + half };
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
  return (element, words, size) => {
    const style = getComputedStyle(element);
    const families = familiesOf(style.fontFamily).filter((family) => !family.startsWith(WORN));
    const bold = Number(style.fontWeight) >= 600;
    const latin = families.findIndex((family) => fonts.facesNamed(family)?.eastAsian === false);
    const rest = [...words].filter((letter) => !eastAsianLetter.test(letter)).join("");
    const reaches = [];
    if (rest.length < [...words].length) {
      // Only a run with such letters of its own has them in the editor's face.
      const text = ownText(element);
      if (!eastAsianLetter.test(text)) return null;
      const own = families.find((family) => fonts.facesNamed(family)?.eastAsian);
      reaches.push(reachOf(faceFor(own ? fonts.facesNamed(own) : fonts.eastAsianFaces(text), bold, false), size));
    }
    // A face of the computer's before it would come first; and letters it hasn't are drawn in faces nobody knows.
    if (latin > 0 || (latin === 0 && !latinLetters.test(rest))) return null;
    if (latin === 0) reaches.push(reachOf(faceFor(fonts.facesNamed(families[0]), bold, style.fontStyle !== "normal"), size));
    if (reaches.includes(null)) return null;
    return { reaches, left: latin === 0 ? null : rest };
  };
}

/**
 * Gives the text drawn in root, and what is drawn in it later (a deck's
 * slides as they come near), the editor's faces: the package's beside this
 * file, or at `base`, the address of its files. `drawn` is called each time
 * text that was drawn in other faces is drawn in them.
 */
export function wearEditorFonts(root, base = new URL("./", import.meta.url).href, drawn = () => undefined) {
  const table = import(new URL("fonts.js", base).href).catch(() => null);
  tables.set(root, table);
  const vendor = new URL("vendor/", base);
  // The faces there were when the text was last measured: another's document may have asked for those still to come.
  let had = come;
  const look = async () => {
    const fonts = await table;
    if (!fonts?.facesNamed) return;
    let changed = false; // whether text goes to another family
    for (const element of root.querySelectorAll("*")) {
      const text = ownText(element);
      if (!text.trim()) continue;
      const style = getComputedStyle(element);
      const families = familiesOf(style.fontFamily);
      const bold = Number(style.fontWeight) >= 600;
      const italic = style.fontStyle !== "normal";
      const latin = families.find((family) => fonts.facesNamed(family)?.eastAsian === false);
      if (latin) wear(vendor, latin, faceFor(fonts.facesNamed(latin), bold, italic), LATIN);
      if (!eastAsianLetter.test(text) || element.dataset.eastAsian) continue;
      const own = families.find((family) => fonts.facesNamed(family)?.eastAsian);
      const named = own ? fonts.facesNamed(own) : fonts.eastAsianFaces(text);
      const family = `${WORN} ${own ?? (/[぀-ヿ]/u.test(text) ? "ja" : "ko")}`;
      wear(vendor, family, faceFor(named, bold, false), EAST_ASIAN);
      element.dataset.eastAsian = family;
      element.style.fontFamily = `"${family}", ${style.fontFamily}`;
      changed = true;
    }
    await Promise.all(worn.values());
    if (!changed && had === come) return;
    had = come;
    drawn();
  };
  let later = 0;
  new MutationObserver(() => {
    window.clearTimeout(later);
    later = window.setTimeout(() => void look(), 200);
  }).observe(root, { childList: true, subtree: true });
  return look();
}
