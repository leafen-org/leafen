import { PdfName, type PdfDict, type PdfDocument, type PdfValue } from "./pdfDocument";
import { isPdfCollection, type PdfCollection } from "./pdfLetters";

/**
 * What the codes of a composite PDF font say with no ToUnicode map beside
 * them, as the server reads the same file (internal/filetext/pdf.go):
 * letters, where the encoding is Unicode's or an older Korean, Japanese or
 * Chinese one; else, where each two bytes are a character's number in one of
 * Adobe's collections, that collection's letters.
 */

/** Gives a character collection's letters by number (pdfLetters.ts). */
export type PdfLetterReader = (collection: PdfCollection) => Promise<readonly string[]>;

export type CompositeCodes = {
  /** Whether the codes say letters at all. */
  known: boolean;
  /** How many bytes the code beginning with this one takes. */
  length(first: number): number;
  text(code: Uint8Array): string;
  /** Whether the collection has no letter for the code: a glyph the font has beside the collection's (0 is one the font itself had none for). */
  lost(code: Uint8Array): boolean;
  /** The character's number, which its width is listed by. */
  number(code: Uint8Array): number;
  /** The width of a code the font lists none for, when its encoding says it. */
  width(code: Uint8Array): number | undefined;
};

/** The older encodings by the names of the CMaps in them, "Johab" being Korean in an order no browser reads. */
const OLDER: ReadonlyArray<[name: RegExp, label: string]> = [
  [/^KSC(?!-Johab)/, "euc-kr"], [/^90(?:ms|pv)-RKSJ/, "shift_jis"], [/^EUC-/, "euc-jp"],
  [/^(?:GBK|GBpc-EUC|GB-EUC)/, "gbk"], [/^(?:B5|ETen|HKscs-B5)/, "big5"],
];

export function utf16(bytes: Uint8Array) {
  let text = "";
  for (let index = 0; index + 1 < bytes.length; index += 2) text += String.fromCharCode((bytes[index]! << 8) | bytes[index + 1]!);
  return text;
}

const asNumber = (code: Uint8Array) => code.reduce((number, byte) => number * 256 + byte, 0);

/** Each letter's number in its collection: the first that has it. */
const numbered = new WeakMap<readonly string[], Map<string, number>>();
function numberOf(letters: readonly string[]) {
  let numbers = numbered.get(letters);
  if (!numbers) {
    numbers = new Map();
    for (const [number, letter] of letters.entries()) if (letter && !numbers.has(letter)) numbers.set(letter, number);
    numbered.set(letters, numbers);
  }
  return numbers;
}

async function collectionOf(document: PdfDocument, descendant: PdfDict | undefined) {
  const system = document.dict(descendant?.get("CIDSystemInfo"));
  const said = async (key: string) => new TextDecoder("latin1").decode(await document.string(system?.get(key)));
  const ordering = await said("Ordering");
  return await said("Registry") === "Adobe" && isPdfCollection(ordering) ? ordering : null;
}

export async function compositeCodes(
  document: PdfDocument,
  encoding: PdfValue | undefined,
  name: string,
  descendant: PdfDict | undefined,
  listsWidths: boolean,
  toldLetters: boolean,
  letters: PdfLetterReader,
): Promise<CompositeCodes> {
  const collection = await collectionOf(document, descendant);
  const unicode = /^Uni.*(?:UCS2|UTF16)/.test(name);
  const older = OLDER.find(([names]) => names.test(name))?.[1];
  if (unicode || older) {
    // The font lists its widths by number, which its letter tells.
    const numbers = listsWidths && collection ? numberOf(await letters(collection)) : null;
    const decoder = older ? new TextDecoder(older) : null;
    const text = (code: Uint8Array) => (decoder ? decoder.decode(code).replaceAll("\ufffd", "") : utf16(code));
    // A lone byte of Shift_JIS from a0 to df is a letter by itself, half as wide.
    const lone = (first: number) => first < 0x81 || older === "shift_jis" && first >= 0xa0 && first <= 0xdf;
    return {
      known: true,
      length: (first) => (!older ? 2 : lone(first) ? 1 : older === "euc-jp" && first === 0x8f ? 3 : 2),
      text,
      lost: () => false,
      number: (code) => numbers?.get(text(code)) ?? asNumber(code),
      width: (code) => (/-HW-/.test(name) && code.length === 1 ? 500 : undefined),
    };
  }
  const identity = encoding instanceof PdfName && /^Identity-[HV]$/.test(name);
  const known = identity && collection && !toldLetters ? await letters(collection) : null;
  return {
    known: Boolean(known),
    length: () => 2,
    text: (code) => known?.[asNumber(code)] ?? "",
    lost: (code) => Boolean(known) && asNumber(code) !== 0 && !known![asNumber(code)],
    number: asNumber,
    width: () => undefined,
  };
}
