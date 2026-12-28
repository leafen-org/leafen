// The one way the screens of every app on the server read a text file they
// draw or bring in themselves (a file opened at its own address is the
// browser's to read, told its letters by the server). A text file says
// nowhere how its letters are written, so its bytes tell: UTF-8, UTF-16 with
// its mark or without, or what the spreadsheets and editors of Windows write
// in Korean (CP949), Japanese (Shift_JIS) and Chinese (GBK), each of which
// turns every word into others when it is read as another. The server tells
// them by the same rule (internal/filetext/text.go): what is changed in one
// is changed in both.

/** A text's characters, and the name TextDecoder has for how they are written. */
export type ReadText = { text: string; letters: string };

/**
 * A text read as its writer saved it, or null where that can't be told.
 * `cut` is a text read from its start only, which may end within a letter:
 * the piece of one is left out.
 */
export function readText(bytes: Uint8Array, cut = false): ReadText | null {
  const read = (letters: string, fatal = true) => ({ text: new TextDecoder(letters, { fatal }).decode(bytes, { stream: cut }), letters });
  // What it reads as in those letters, or null where a byte doesn't read.
  const tried = (letters: string) => {
    try {
      return read(letters);
    } catch {
      return null;
    }
  };
  if (bytes[0] === 0xff && bytes[1] === 0xfe) return read("utf-16le", false);
  if (bytes[0] === 0xfe && bytes[1] === 0xff) return read("utf-16be", false);
  const unmarked = unmarkedUTF16(bytes, cut), utf8 = tried("utf-8");
  if (unmarked && (!utf8 || unmarked.apart)) return read(unmarked.letters, false);
  if (utf8) return utf8;
  const korean = tried("euc-kr"), seen = korean && mostlyHangul(korean.text) ? pairsOf(bytes, koreanPair) : null;
  if (korean && seen && surelyKorean(korean.text, seen)) return korean;
  const other = (likely(pairsOf(bytes, japanesePair, 0xa1, 0xdf), 8) && tried("shift_jis")) || (likely(pairsOf(bytes, chinesePair), 9) && tried("gb18030"));
  // Words of Latin letters alone, an apostrophe or an accent in each, read as CP949 too.
  return other || (korean && seen && seen.inWords < seen.all ? korean : null);
}

/**
 * A text to show, whatever its letters. One that can't be told is UTF-8 with
 * some bytes broken, each shown as "�" among words that read, where most of
 * its letters beyond ASCII read so, and Windows-1252 otherwise.
 */
export function readShownText(bytes: Uint8Array, cut = false): ReadText {
  const told = readText(bytes, cut);
  if (told) return told;
  const broken = new TextDecoder().decode(bytes, { stream: cut });
  let wide = 0, lost = 0;
  for (const character of broken) {
    if (character < "\u0080") continue;
    wide += 1;
    if (character === "�") lost += 1;
  }
  return lost * 2 < wide ? { text: broken, letters: "utf-8" } : { text: new TextDecoder("windows-1252").decode(bytes), letters: "windows-1252" };
}

/**
 * UTF-16 with no mark, told by its line ends, separators and digits: each is
 * an ASCII character beside a NUL, on the one side all through, and a text
 * holds no NUL nor another control character in any other writing. `apart` is
 * where most of its bytes, two and two, aren't both a letter's of ASCII: one
 * that reads as UTF-8 too is a text of those with a NUL left in it, otherwise.
 */
function unmarkedUTF16(bytes: Uint8Array, cut: boolean): { letters: string; apart: boolean } | null {
  let end = bytes.length;
  while (end && !bytes[end - 1]) end -= 1;
  const nul = bytes.indexOf(0), units = bytes.length >> 1;
  if (nul < 0 || nul >= end || (bytes.length % 2 && !cut)) return null;
  const printed = (byte: number) => byte >= 0x20 && byte < 0x7f;
  let both = 0;
  // How many of its characters are ASCII's in that order, what parts words and lines before all else (a Hanja or
  // a wide space turned over is a letter or a digit), or -1 where one is no text's.
  const plain = (high: number) => {
    let ascii = 0, marks = 0, open = false;
    both = 0;
    for (let at = 0; at < units * 2; at += 2) {
      const unit = (bytes[at + high] << 8) | bytes[at + 1 - high], low = unit >= 0xdc00 && unit < 0xe000;
      if (low !== open || unit >= 0xfffe || (unit < 0x20 && (unit < 9 || unit > 13))) return -1;
      open = unit >= 0xd800 && unit < 0xdc00;
      if (unit < 0x7f) ascii += 1;
      if (unit <= 0x20 || unit === 0x2c || unit === 0x3b) marks += 1;
      if (printed(bytes[at]) && printed(bytes[at + 1])) both += 1;
    }
    return open && !cut ? -1 : marks * units + ascii;
  };
  const big = plain(0), little = plain(1);
  return Math.max(little, big) > 0 ? { letters: little >= big ? "utf-16le" : "utf-16be", apart: both * 2 < units } : null;
}

/** What a text's characters of two bytes are, read in one writing: how many, those `usual` in it, those with none beside them, and those within a word of Latin letters. */
type Pairs = { all: number; usual: number; alone: number; inWords: number };

const latin = (byte: number) => (byte >= 0x41 && byte <= 0x5a) || (byte >= 0x61 && byte <= 0x7a);

/** Counts them; `narrow` to `narrowTo` are the bytes beyond ASCII that are a character each. */
function pairsOf(bytes: Uint8Array, usual: (lead: number, trail: number) => boolean, narrow = 0x100, narrowTo = 0): Pairs {
  const pairs = { all: 0, usual: 0, alone: 0, inWords: 0 };
  // Where the character of two bytes before this one ended, and whether it stood beside another.
  let ended = -1, beside = true;
  for (let at = 0; at < bytes.length; at += 1) {
    const lead = bytes[at];
    if (lead < 0x80 || (lead >= narrow && lead <= narrowTo)) continue;
    if (at + 1 >= bytes.length) break;
    const trail = bytes[at + 1], follows = ended === at;
    if (!follows && !beside) pairs.alone += 1;
    beside = follows;
    pairs.all += 1;
    if (usual(lead, trail)) pairs.usual += 1;
    if (at && latin(bytes[at - 1]) && !follows && (latin(trail) || (at + 2 < bytes.length && latin(bytes[at + 2])))) pairs.inWords += 1;
    at += 1;
    ended = at + 1;
  }
  if (!beside) pairs.alone += 1;
  return pairs;
}

/** A syllable of the 2,350 Korean is written with; the rest of CP949's stand where Shift_JIS has its letters. */
const koreanPair = (lead: number, trail: number) => lead >= 0xb0 && lead <= 0xc8 && trail >= 0xa1;
/** Kana, the kanji most used, and full-width marks and letters. */
const japanesePair = (lead: number, trail: number) => (lead >= 0x81 && lead <= 0x83) || (lead >= 0x88 && lead <= 0x97) || (lead === 0x98 && trail <= 0x72);
/** The characters most used in simplified Chinese, and its marks. */
const chinesePair = (lead: number, trail: number) => trail >= 0xa1 && ((lead >= 0xa1 && lead <= 0xa3) || (lead >= 0xb0 && lead <= 0xd7));

/** Whether a text is written so: so many in ten of its characters are ones used there, and most stand beside another, as an accent or an apostrophe among Latin letters doesn't. */
const likely = ({ all, usual, alone }: Pairs, inTen: number) => all > 1 && usual * 10 >= all * inTen && alone * 2 <= all;

/**
 * Whether text read as CP949 is Korean: most of what isn't ASCII is Hangul.
 * Accented Latin letters side by side can read as CP949 too, as Hanja
 * ("éè" as one character), and aren't.
 */
function mostlyHangul(text: string) {
  let wide = 0, hangul = 0;
  for (const character of text) {
    if (character < "\u0080") continue;
    wide += 1;
    if (isHangul(character)) hangul += 1;
  }
  return hangul * 2 >= wide;
}

const isHangul = (character: string) => (character >= "\uac00" && character <= "\ud7a3") || (character >= "\u3131" && character <= "\u318e");

/** The syllables most Korean is made of. Chinese read as CP949 is Hangul and Hanja mixed, few of them these. */
const mostUsed = "이다니지에기로서스는을하가를사그인시요리수보의있정일은없자만소으고용전제면한어주도아대원업관바세해여공성구부장명번호금액과상";

/**
 * Whether text that reads as Hangul in CP949 needs no look at how else it
 * reads: most of its Hangul is what Korean is written with, and any Hanja
 * stands among words of Korean.
 */
function surelyKorean(text: string, { all, usual, inWords }: Pairs) {
  if (inWords === all) return false;
  let hangul = 0, used = 0, hanja = 0;
  for (const character of text) {
    if (isHangul(character)) {
      hangul += 1;
      if (mostUsed.includes(character)) used += 1;
    } else if ((character >= "\u4e00" && character <= "\u9fff") || (character >= "\uf900" && character <= "\ufaff")) hanja += 1;
  }
  return usual * 2 >= hangul && (!hanja || used * 3 >= hangul);
}
