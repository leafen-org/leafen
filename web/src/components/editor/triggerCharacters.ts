import i18next from "i18next";

/**
 * Whether a character typed opens the "/" menu, an input method's one-piece
 * commit too: "/" and the full-width "／" — and "；" too with the app in
 * Japanese. These keys also leave keyboard mode as it was (keyboardMode).
 */
export function isSlashCharacter(char: string | undefined) {
  return char === "/" || char === "／" || (char === "；" && !!i18next.language?.startsWith("ja"));
}

/**
 * The trigger a character typed stands for, or null: "/" as above; "@" and
 * "+" by their compatibility form, so a full-width "＠" or "＋" opens their
 * menus too; ":" and "[" only as themselves (a full-width "："
 * opens no emoji menu there).
 */
export function triggerFor(char: string | undefined): "/" | "@" | "+" | ":" | "[" | null {
  if (!char) return null;
  if (isSlashCharacter(char)) return "/";
  const plain = char.normalize("NFKD");
  if (plain === "@" || plain === "+") return plain;
  return char === ":" || char === "[" ? char : null;
}
