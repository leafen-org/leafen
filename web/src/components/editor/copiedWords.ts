import type { TextSpan } from "@/lib/types";
import { titleOnOneLine } from "../page/titlePaste";
import { copiedLinkWords } from "./addressWords";

const MARKS = ["bold", "italic", "underline", "strikethrough", "code", "color", "background"] as const;

/** Whether a piece of text is a mention or an equation, which its words alone don't say. */
export const namesThings = (span: TextSpan) => span.mention !== undefined || span.equation !== undefined;

/** Copied words with no formatting, as other apps read them, but for the mentions and equations among them. */
export function plainWords(spans: readonly TextSpan[]): TextSpan[] {
  return spans.map((span) => {
    if (!namesThings(span)) return { text: copiedLinkWords(span.text, span.link) };
    const kept = { ...span };
    for (const mark of MARKS) delete kept[mark];
    return kept;
  });
}

/** Pasted lines as a field of one line holds them (titleOnOneLine), a space where they broke. */
export function spansOnOneLine(spans: readonly TextSpan[]): TextSpan[] {
  const words: TextSpan[] = [];
  for (const span of spans) {
    const text = titleOnOneLine(span.text);
    if (text !== span.text && !text.trim() && (!words.length || /\s$/u.test(words.at(-1)!.text))) continue;
    words.push(text === span.text ? span : { ...span, text });
  }
  while (words.length && !namesThings(words.at(-1)!) && !words.at(-1)!.text.trim()) words.pop();
  return words;
}
