// The fonts the More fonts window offers, as the original's library does:
// those Office and Hangul files are written in, which the editors draw with
// their free twins (the documents' fonts, 2026-12-14), and the twins by their
// own names. Listed by how often files use them; each with its script and its
// kind, the window's two filters.
export type Script =
  | "arabic" | "bengali" | "hans" | "hant" | "devanagari" | "ethiopic" | "gujarati" | "gurmukhi" | "hebrew" | "japanese" | "kannada"
  | "khmer" | "korean" | "latin" | "malayalam" | "myanmar" | "sinhala" | "symbol" | "tamil" | "telugu" | "thai";
export type Kind = "display" | "handwriting" | "mono" | "serif" | "sans";

const each = (script: Script, kind: Kind, ...names: string[]): [string, Script, Kind][] => names.map((name) => [name, script, kind]);

export const library: [name: string, script: Script, kind: Kind][] = [
  ...each("latin", "sans", "Arial", "Calibri", "Helvetica", "Verdana", "Tahoma", "Segoe UI", "Aptos", "Trebuchet MS", "Calibri Light", "Century Gothic"),
  ...each("latin", "serif", "Times New Roman", "Cambria", "Georgia", "Garamond", "Palatino Linotype", "Book Antiqua", "Constantia", "Bookman Old Style", "Century Schoolbook"),
  ...each("korean", "sans", "맑은 고딕", "굴림", "돋움", "나눔고딕", "함초롬돋움", "본고딕", "Noto Sans KR"),
  ...each("korean", "serif", "바탕", "함초롬바탕", "나눔명조", "휴먼명조", "HY견명조", "본명조", "Noto Serif KR"),
  ...each("korean", "mono", "굴림체", "돋움체", "바탕체", "나눔고딕코딩"),
  ...each("korean", "handwriting", "궁서", "궁서체"),
  ...each("korean", "display", "HY헤드라인M"),
  ...each("latin", "mono", "Courier New", "Consolas", "Courier"),
  ...each("latin", "handwriting", "Comic Sans MS"),
  ...each("latin", "sans", "Candara", "Corbel", "Noto Sans", "Inter", "Liberation Sans", "Carlito", "Selawik"),
  ...each("latin", "serif", "Times", "Liberation Serif", "Caladea", "Gelasio", "EB Garamond", "TeX Gyre Pagella", "TeX Gyre Schola", "TeX Gyre Bonum"),
  ...each("latin", "sans", "TeX Gyre Adventor"),
  ...each("latin", "mono", "Liberation Mono"),
  ...each("latin", "handwriting", "Comic Relief"),
  ...each("japanese", "sans", "MS ゴシック", "MS Pゴシック", "メイリオ", "游ゴシック", "MS UI Gothic", "IPAゴシック", "IPAPゴシック", "BIZ UDPゴシック", "Noto Sans JP"),
  ...each("japanese", "serif", "MS 明朝", "MS P明朝", "游明朝", "IPA明朝", "IPAP明朝", "BIZ UDP明朝", "Noto Serif JP"),
  ...each("hans", "sans", "微软雅黑", "黑体", "等线", "Noto Sans SC"),
  ...each("hans", "serif", "宋体", "新宋体", "Noto Serif SC"),
  ...each("hans", "handwriting", "楷体", "仿宋", "霞鹜文楷", "朱雀仿宋"),
  ...each("hant", "sans", "微軟正黑體", "Noto Sans TC"),
  ...each("hant", "serif", "新細明體", "細明體", "Noto Serif TC"),
  ...each("hant", "handwriting", "標楷體", "霞鹜文楷 TC"),
  ...each("arabic", "serif", "Simplified Arabic", "Traditional Arabic", "Sakkal Majalla", "Arabic Typesetting", "Amiri", "Noto Naskh Arabic"),
  ...each("arabic", "sans", "Noto Sans Arabic"),
  ...each("arabic", "handwriting", "Jameel Noori Nastaleeq", "Urdu Typesetting", "Noto Nastaliq Urdu"),
  ...each("hebrew", "serif", "David", "FrankRuehl", "David Libre", "Frank Ruhl Libre"),
  ...each("hebrew", "sans", "Miriam", "Narkisim", "Gisha", "Miriam Libre", "Noto Sans Hebrew"),
  ...each("thai", "serif", "Angsana New", "Browallia New"),
  ...each("thai", "sans", "Cordia New", "TH Sarabun New", "Leelawadee UI", "Sarabun", "Noto Sans Thai"),
  ...each("devanagari", "sans", "Mangal", "Nirmala UI", "Utsaah", "Noto Sans Devanagari"),
  ...each("devanagari", "serif", "Aparajita", "Kokila", "Tiro Devanagari Hindi"),
  ...each("bengali", "sans", "Vrinda", "Shonar Bangla", "Hind Siliguri", "Noto Sans Bengali"),
  ...each("gujarati", "sans", "Shruti", "Noto Sans Gujarati"),
  ...each("gurmukhi", "sans", "Raavi", "Noto Sans Gurmukhi"),
  ...each("kannada", "sans", "Tunga", "Noto Sans Kannada"),
  ...each("malayalam", "sans", "Kartika", "Noto Sans Malayalam"),
  ...each("tamil", "sans", "Latha", "Vijaya", "Noto Sans Tamil"),
  ...each("telugu", "sans", "Gautami", "Vani", "Noto Sans Telugu"),
  ...each("sinhala", "sans", "Iskoola Pota", "Noto Sans Sinhala"),
  ...each("khmer", "sans", "Khmer UI", "DaunPenh", "Noto Sans Khmer"),
  ...each("myanmar", "sans", "Myanmar Text", "Noto Sans Myanmar"),
  ...each("ethiopic", "sans", "Nyala", "Ebrima", "Noto Sans Ethiopic"),
  ...each("symbol", "display", "Symbol", "Wingdings", "Webdings"),
];

/** The scripts in the order the original's filter lists them (by their English names). */
export const scripts: Script[] = [
  "arabic", "bengali", "hans", "hant", "devanagari", "ethiopic", "gujarati", "gurmukhi", "hebrew", "japanese", "kannada", "khmer", "korean",
  "latin", "malayalam", "myanmar", "sinhala", "symbol", "tamil", "telugu", "thai",
];
export const kinds: Kind[] = ["display", "handwriting", "mono", "serif", "sans"];

const keptAt = "leafen:office:myFonts";

/** The fonts the person added to their list (My fonts). */
export function myFonts(): string[] {
  try {
    const kept = JSON.parse(window.localStorage.getItem(keptAt) ?? "[]") as unknown;
    return Array.isArray(kept) ? kept.filter((name): name is string => typeof name === "string") : [];
  } catch {
    return [];
  }
}

export const keepMyFonts = (names: string[]) => window.localStorage.setItem(keptAt, JSON.stringify(names));
