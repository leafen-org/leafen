import type { Block, BlockContent, BlockType } from "./types";
import { blockSpec } from "./blockSemantics";
import { personValue, storePersonValue } from "./browserStorage";
import { PLAIN_TEXT_CODE_LANGUAGE } from "@/codeLanguages.generated";

// A new code block — "/코드", "```", a line turned into code — takes the
// language its person last chose in a code block's picker on this browser,
// Plain Text until they choose one, so a person writing in one language
// keeps writing in it (after Python was chosen in one, the next "/코드" and
// "```" begin as Python; it is kept per person on the browser).
const CODE_BLOCK_LANGUAGE = "code-block-language";

export function newCodeBlockLanguage(): string {
  return personValue(CODE_BLOCK_LANGUAGE)?.trim() || PLAIN_TEXT_CODE_LANGUAGE;
}

export function rememberCodeBlockLanguage(language: string): void {
  if (language.trim()) storePersonValue(CODE_BLOCK_LANGUAGE, language.trim());
}

// A callout made in the editor by a person who has given none another look
// is gray with the light bulb, by "/콜아웃" and "콜아웃 · 전환" alike, with
// nothing kept on the browser. One with no color is the "default", a box
// drawn with a line. A look the person gave one is kept on the browser, as
// below.
export const NEW_CALLOUT_COLOR = "gray_background";
export const NEW_CALLOUT_ICON = { icon: "💡", iconType: "emoji" } as const;

// Until its person gives a callout another look: a callout made on the
// screen takes the icon and the color they last gave one on this browser, so
// a person's callouts look alike without picking again (after a callout's
// icon is picked, the next "/콜아웃" has it, on that page and on another
// after a reload; after it is taken away, the next has none; after a callout
// is made blue, the next is blue), the two kept per person on the browser.
const CALLOUT_ICON = "callout-block-icon";
const CALLOUT_COLOR = "callout-block-color";
const CALLOUT_ICON_KEYS = ["icon", "iconType", "customEmojiId"] as const;

/** A new callout's color and icon: its person's last, else gray with the light bulb. */
export function newCalloutLook(): Record<string, unknown> {
  let icon: Record<string, unknown> = { ...NEW_CALLOUT_ICON };
  try {
    const kept = JSON.parse(personValue(CALLOUT_ICON) ?? "null") as Record<string, unknown> | null;
    if (kept && typeof kept.icon === "string" && typeof kept.iconType === "string") icon = kept;
  } catch { /* a value that can't be read is none kept */ }
  return { color: personValue(CALLOUT_COLOR) || NEW_CALLOUT_COLOR, ...icon };
}

/** Keeps what a change to a callout's color or icon gives it, for the next one made. */
export function rememberCalloutLook(change: Record<string, unknown>): void {
  if ("color" in change) storePersonValue(CALLOUT_COLOR, typeof change.color === "string" ? change.color : "default");
  if (typeof change.iconType !== "string") return;
  const icon = Object.fromEntries(CALLOUT_ICON_KEYS.filter((key) => typeof change[key] === "string" && change[key]).map((key) => [key, change[key]]));
  storePersonValue(CALLOUT_ICON, JSON.stringify({ icon: "", ...icon }));
}

export function contentForBlockTypeChange(
  textContent: BlockContent,
  previousBlock: Pick<Block, "type" | "content"> | undefined,
  nextType: BlockType
): BlockContent {
  const semantics = blockSpec(nextType);
  if (semantics.typeChangeContent === "clear") return { rich: [] };
  if (semantics.newContent !== "javascript_code") return textContent;
  if (previousBlock?.type !== "code") {
    return { ...textContent, language: newCodeBlockLanguage() };
  }
  if (!previousBlock.content) return textContent;
  return {
    ...previousBlock.content,
    rich: textContent.rich,
  };
}
