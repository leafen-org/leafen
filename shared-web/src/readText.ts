// The one way the screens of every app on the server read a text file they
// draw or bring in themselves (a file opened at its own address is the
// browser's to read, told its letters by the server). A text file says
// nowhere how its letters are written, so its bytes tell: UTF-8, UTF-16 with
// its mark, or CP949, which older Korean programs write and which read as
// UTF-8 turns every word into "�".

/** A text's characters, and the name TextDecoder has for how they are written. */
export type ReadText = { text: string; letters: string };

/**
 * A text read as its writer saved it, or null where that can't be told.
 * `cut` is a text read from its start only, which may end within a letter:
 * the piece of one is left out.
 */
export function readText(bytes: Uint8Array, cut = false): ReadText | null {
  const read = (letters: string, fatal: boolean) => ({ text: new TextDecoder(letters, { fatal }).decode(bytes, { stream: cut }), letters });
  if (bytes[0] === 0xff && bytes[1] === 0xfe) return read("utf-16le", false);
  if (bytes[0] === 0xfe && bytes[1] === 0xff) return read("utf-16be", false);
  try {
    return read("utf-8", true);
  } catch {
    // Not UTF-8; Korean is tried next.
  }
  try {
    const korean = read("euc-kr", true);
    if (mostlyHangul(korean.text)) return korean;
  } catch {
    // Not CP949 either.
  }
  return null;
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
 * Whether text read as CP949 is Korean: most of what isn't ASCII is Hangul.
 * Accented Latin letters side by side can read as CP949 too, as Hanja
 * ("éè" as one character), and aren't.
 */
function mostlyHangul(text: string) {
  let wide = 0, hangul = 0;
  for (const character of text) {
    const code = character.codePointAt(0)!;
    if (code < 0x80) continue;
    wide += 1;
    if ((code >= 0xac00 && code <= 0xd7a3) || (code >= 0x3131 && code <= 0x318e)) hangul += 1;
  }
  return hangul * 2 >= wide;
}
