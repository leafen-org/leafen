// A Word file's dates (a date picker: w:date) whose picture isn't one. The
// office's screens put dates in with the picture of the person's language,
// and in five languages that picture came with its letters translated:
// "dd/MM/aaaa" writes the letters "aaaa" where the year goes, and "mm" is
// the minute's. Such a date shows wrong each time a day is picked in it, so
// the engine is handed the file with those pictures right, and with the day
// kept beside each shown in it again. Only these five are read otherwise, and
// only in a picker as the engine makes one (its language always en-US): any
// other picture is what someone chose. The file itself is written so
// only once the person changes it; a date put in as plain words stays.

import { withPlainEmoji } from "./word-emoji.js";
import { bytesOf, written, zipped } from "./zip-parts.js";

/** Each picture that isn't one, the right one, and what the engine wrote of a day with the wrong one. */
const wrong = new Map([
  ["dd-mm-jjjj", ["dd-MM-yyyy", ({ day }) => `${day}-00-jjjj`]],
  ["dd/mm/aaaa", ["dd/MM/yyyy", ({ day }) => `${day}/00/aaaa`]],
  ["dd/MM/aaaa", ["dd/MM/yyyy", ({ day, month }) => `${day}/${month}/aaaa`]],
  ["д. м. г.", ["d. M. yyyy.", () => "д. м. г."]],
  ["මාසය/දිනය/වසර", ["yyyy-MM-dd", () => "මාසය/දිනය/වසර"]],
]);

/** The parts a picker or an emoji may be in: the text, what stands around and below it, and comments on it. */
const holding = /^word\/(?:document|header\d*|footer\d*|footnotes|endnotes|comments)\.xml$/u;

const shownIn = (picture, { year, month, day }) =>
  picture.replace("yyyy", year).replace("MM", month).replace("dd", day).replace("M", String(Number(month))).replace("d", String(Number(day)));

const picker = /<w:date\b((?:[^>]*[^/>])?)>((?:(?!<\/w:date>)[\s\S])*?<w:dateFormat w:val=")([^"]*)("(?:(?!<\/w:date>)[\s\S])*<\/w:date>)((?:(?!<w:sdt>|<\/w:sdt>)[\s\S])*)/gu;
const firstWords = /(<w:sdtContent>(?:(?!<w:t[ >])[\s\S])*<w:t(?: [^>]*)?>)([^<]*)(<\/w:t>)/u;

/** A part with the pictures right, or null where it has none that isn't. */
export function withRightPictures(xml) {
  let mended = false;
  const made = xml.replace(picker, (whole, attributes, before, picture, after, rest) => {
    const [right, wrote] = wrong.get(picture) ?? [];
    if (!right || !/<w:lid w:val="en-US"\s*\/>/u.test(before + after)) return whole;
    mended = true;
    const [, year, month, day] = /\bw:fullDate="(\d{4})-(\d\d)-(\d\d)/u.exec(attributes) ?? [];
    const shown = !year ? rest : rest.replace(firstWords, (all, open, words, close) =>
      (words === wrote({ year, month, day }) ? `${open}${shownIn(right, { year, month, day })}${close}` : all));
    return `<w:date${attributes}>${before}${right}${after}${shown}`;
  });
  return mended ? made : null;
}

/** The file as its engine is to read it: a Word file's date pictures right and its emoji as text; null where it is to read it as it is. */
export async function forEngine(kind, bytes) {
  if (kind !== "docx") return null;
  try {
    const zip = await zipped(bytes);
    const parts = new Map();
    for (const name of Object.keys(zip.files).filter((name) => holding.test(name))) {
      const xml = new TextDecoder().decode(await bytesOf(zip, name));
      const plain = withPlainEmoji(xml);
      const made = xml.includes("<w:dateFormat") ? withRightPictures(plain ?? xml) : null;
      if (made ?? plain) parts.set(name, made ?? plain);
    }
    return parts.size ? await written(zip, parts) : null;
  } catch {
    // What can't be read here the engine says so of itself.
    return null;
  }
}
