// An emoji's short name as it is written between colons: lower-case letters of
// any script — the workspace's own emoji are named in the language its people
// write in —, the marks letters carry, digits, "_", "+", "'" and "-". One
// pattern, so an emoji that can be named can be typed and is drawn wherever its
// name stands (the server's: internal/messenger/nameform).

export const EMOJI_LETTER = "[\\p{Ll}\\p{Lo}\\p{Lm}\\p{M}\\p{N}_+'-]";

/** Finds each ":name:", its skin tone with it, the name the first group. */
export const emojiWritten = () => new RegExp(`:(${EMOJI_LETTER}+(?:::skin-tone-[2-6])?):`, "gu");
