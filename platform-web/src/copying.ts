// Copying a text for an app (sdk/platform/ui/leafen.js copyText): over plain
// http, as on a network at home, a browser gives an app's screen no clipboard,
// and this page, which is Leafen's, copies there as Leafen's own screens do.
// It puts something on a person's clipboard only for an app that names
// "clipboard-write", as they pressed in it. Where the browser lets this page
// copy nothing either, the text stands in a window, chosen, to copy by hand.
import { copyText, copyTextWith } from "@leafen/shared-web/copyText";
import { pressedInApp } from "./appPress";
import { openWindow } from "./appWindow";
import { element } from "./parts";
import { refusal } from "./refusals";
import { wordsIn } from "./words";

/** The most an app may have copied at once, in characters. */
const most = 1024 * 1024;

/** Copies a text, and answers whether it is on the clipboard; where it isn't, it is left to its window to be copied by hand. */
export async function copied(text: string): Promise<boolean> {
  let there = true;
  copyTextWith({ byHand: () => { there = false; } });
  return (await copyText(text)) && there;
}

/** A button that copies a text and says so; where the browser copies nothing, the field that has the text is chosen. */
export function copyButton(words: { copy: string; copied: string }, text: string, field: HTMLElement): HTMLButtonElement {
  const button = element("button", words.copy, "first");
  button.type = "button";
  button.setAttribute("aria-live", "polite");
  button.addEventListener("click", async () => {
    const there = await copied(text);
    if (!there) field.focus();
    button.textContent = there ? words.copied : words.copy;
  });
  return button;
}

/** Copies the text an app's screen asked to have copied; may is whether this app may, undefined where it doesn't name the part. */
export async function copyForApp(language: string, asked: { text?: unknown }, may: boolean | undefined): Promise<object> {
  const no = (code: string) => ({ ok: false, ...refusal(language, code) }), { text } = asked;
  if (may === undefined) return no("not_declared");
  if (!may) return no("not_approved");
  if (typeof text !== "string" || !text) return no("request");
  if (text.length > most) return no("size");
  if (!(await pressedInApp())) return no("not_pressed");
  if (await copied(text)) return { ok: true, copied: true };
  return (await showText(text, language)) ? { ok: true, copied: false } : no("not_pressed");
}

/** Shows the text in a window, chosen; done as it closes. */
function showText(text: string, language: string): Promise<boolean> {
  const words = wordsIn(language, "copying"), said = wordsIn(language, "guests");
  const field = element("textarea", undefined, "link");
  field.readOnly = true;
  field.value = text;
  field.rows = 4;
  field.dir = "auto";
  field.setAttribute("aria-label", words.title);
  field.addEventListener("focus", () => field.select());
  return openWindow({ asked: true, language, label: words.title, name: { copyByHand: "" }, first: () => field, draw: (over) => {
    const leave = element("button", said.close);
    leave.type = "button";
    leave.addEventListener("click", () => over.close(true));
    const acts = element("div", undefined, "acts");
    acts.append(copyButton({ copy: words.copy, copied: said.copied }, text, field), leave);
    over.card.replaceChildren(element("h2", words.title), element("p", words.body), field, acts);
  } });
}
