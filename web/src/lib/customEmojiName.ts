import { listWorkspaceCustomEmojis } from "@/lib/customEmoji";
import type { Session } from "@/types";

// The name a custom emoji takes, as the server holds it to (custom_emoji_name.go): it is written in text between two
// colons, so letters that aren't capitals, with the marks and the lengthening signs their script writes with, digits,
// "-" and "_".
const TAKEN = "\\p{Ll}\\p{Lo}\\p{Lm}\\p{M}\\p{Nd}_\\-";
const FITS = new RegExp(`^[${TAKEN}]+$`, "u");
const NOT_TAKEN = new RegExp(`[^${TAKEN}]`, "gu");
const NAME_LENGTH = 100;

export function customEmojiNameFits(name: string) {
  return FITS.test(name);
}

/** The name an emoji starts with from its picture's file: in lower case, a "-" for each character a name doesn't take. */
export function emojiNameOfFile(file: File) {
  const name = file.name.replace(/\.[^.]+$/u, "").normalize("NFC").toLowerCase().replace(NOT_TAKEN, "-");
  return Array.from(name).slice(0, NAME_LENGTH).join("");
}

/** A name as it is typed: a "-" for each space, everything else left for the field to say. */
export function typedCustomEmojiName(value: string) {
  return value.replace(/\s/gu, "-");
}

/** Two names are one however they are cased. */
export function customEmojiNameKey(name: string) {
  return name.normalize("NFC").toLowerCase();
}

/** Every emoji's name in a workspace, by its key, with the emoji's ID. */
export async function readCustomEmojiNames(session: Session, workspaceId: string, signal: AbortSignal) {
  const names = new Map<string, string>();
  let cursor: string | undefined;
  do {
    const page = await listWorkspaceCustomEmojis(session, workspaceId, { cursor, limit: 100, signal });
    for (const emoji of page.items) names.set(customEmojiNameKey(emoji.name), emoji.id);
    cursor = page.hasMore ? page.nextCursor ?? undefined : undefined;
  } while (cursor);
  return names;
}
