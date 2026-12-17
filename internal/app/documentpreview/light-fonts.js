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

// A file of the package's vendor folder, unpacked where it is kept compressed; null where it can't be had.
const files = new Map();
function bytesOf(vendor, file) {
  const address = new URL(file, vendor).href;
  if (!files.has(address)) {
    files.set(address, fetch(address).then((answer) => {
      if (!answer.ok || !answer.body) return null;
      const body = file.endsWith(".gz") ? answer.body.pipeThrough(new DecompressionStream("gzip")) : answer.body;
      return new Response(body).arrayBuffer();
    }).catch(() => null));
  }
  return files.get(address);
}

// The faces given to the page, by family, weight, style and letters: each once.
const worn = new Map();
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
        return;
      } catch {
        // The next file of the face, else the computer's.
      }
    }
  })());
}

const familiesOf = (list) => list.split(",").map((family) => family.trim().replace(/^["']|["']$/gu, "")).filter(Boolean);
const ownText = (element) => [...element.childNodes].filter((node) => node.nodeType === Node.TEXT_NODE).map((node) => node.data).join("");

/** The face of a font's faces that draws text of this weight and slant: the nearest where it has none such. */
function faceFor(named, bold, italic) {
  const weighs = (face) => (face.weight >= 600) === bold;
  return named.faces.find((face) => weighs(face) && (face.style === "italic") === italic) ?? named.faces.find(weighs) ?? named.faces[0];
}

/**
 * Gives the text drawn in root, and what is drawn in it later (a deck's
 * slides as they come near), the editor's faces: the package's beside this
 * file, or at `base`, the address of its files.
 */
export function wearEditorFonts(root, base = new URL("./", import.meta.url).href) {
  const table = import(new URL("fonts.js", base).href).catch(() => null);
  const vendor = new URL("vendor/", base);
  const look = async () => {
    const fonts = await table;
    if (!fonts?.facesNamed) return;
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
      const family = `Leafen East Asian ${own ?? (/[぀-ヿ]/u.test(text) ? "ja" : "ko")}`;
      wear(vendor, family, faceFor(named, bold, false), EAST_ASIAN);
      element.dataset.eastAsian = family;
      element.style.fontFamily = `"${family}", ${style.fontFamily}`;
    }
  };
  let later = 0;
  new MutationObserver(() => {
    window.clearTimeout(later);
    later = window.setTimeout(() => void look(), 200);
  }).observe(root, { childList: true, subtree: true });
  return look();
}
