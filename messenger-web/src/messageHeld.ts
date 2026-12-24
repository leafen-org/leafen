// What a message without words holds — files, a section shared, someone's
// contact, a message forwarded —, said in the lines that tell of messages by
// their words alone: the DMs tab, the activity, the search's newest. Notices
// say the same (internal/messenger/plain_words.go).
import type { MessageHeld } from "./clientWire.generated";
import type { RawMessage } from "./raw";
import type { Words } from "./words";

/** What a whole message holds, where it has no words. */
export function heldIn(message: Pick<RawMessage, "text" | "files" | "attachments"> | undefined): MessageHeld | undefined {
  if (!message || message.text) return undefined;
  const files = message.files ?? [];
  if (files[0]) return { kind: "file", name: files[0].title || files[0].name || "", count: files.length };
  const card = Array.isArray(message.attachments) ? (message.attachments[0] as Record<string, unknown> | undefined) : undefined;
  if (typeof card?.shared_section === "string") return { kind: "section", name: String(card.fallback ?? ""), count: 1 };
  if (card?.is_contact === true) return { kind: "contact", name: String(card.author_name ?? ""), count: 1 };
  return card?.is_share === true ? { kind: "forward", name: "", count: 1 } : undefined;
}

/** That, in words; "" for a message that holds none of it. */
export function heldWords(t: Words, held: MessageHeld | undefined): string {
  if (!held) return "";
  if (held.count > 1) return t("heldFiles", { count: held.count });
  const { name } = held;
  return held.kind === "file" ? t("heldFile", { name }) : held.kind === "section" ? t("heldSection", { name }) : held.kind === "contact" ? t("heldContact", { name }) : t("heldForward");
}
