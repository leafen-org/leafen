// The one way the screens of every app on the server copy text (2026-10-26:
// buttons that called the browser's clipboard themselves copied nothing over
// plain http on the local network, where it is missing, or in a window that
// refuses it). The browser's clipboard first, then a hidden text box, then a
// way the app adds (the desktop app's own clipboard, for the documents);
// where none copies, a small card shows the text selected to copy by hand,
// and the copy counts as done, so the person isn't told it failed when the
// text is in front of them.
//
// An app says once, as it starts, what it adds (copyTextWith): the words
// under the card's text in the reader's language, and its own card where it
// draws one in its own layers (the documents'). The card here draws its
// place and shape only; its colours are the app's, named by the custom
// properties below, which each app sets from its own palette:
//   --copy-by-hand-card    the card's background
//   --copy-by-hand-shadow  the card's shadow
//   --copy-by-hand-field   the text's box
//   --copy-by-hand-ring    the box's ring while it has the focus
//   --copy-by-hand-text    the text
//   --copy-by-hand-hint    the words under it

import { readClipboard } from "./clipboardRead";
import { fieldEscape } from "./fieldKeyBoundary";

export type CopyTextWays = {
  /** A way to copy after the page's own, such as the desktop app's clipboard; whether it copied. */
  further?: (text: string) => Promise<boolean>;
  /** Shows the text to copy by hand, in place of the card here. */
  byHand?: (text: string, opener: HTMLElement | null) => void | Promise<void>;
  /** The words under the card's text, in the reader's language. */
  hint?: () => string;
};

let ways: CopyTextWays = {};

/**
 * Where the box and the card here stand: in the browser's own dialog that is
 * open over the page, where one is — the page under it takes no focus, so a
 * box there copied nothing —, else in the page.
 */
const ground = (): HTMLElement => [...document.querySelectorAll<HTMLElement>("dialog[open]")].at(-1) ?? document.body;

/** What an app adds to the one way, as it starts. */
export function copyTextWith(added: CopyTextWays): void {
  ways = { ...ways, ...added };
}

/** Copies text the one way; whether it was copied or shown to copy by hand. */
export async function copyText(text: string): Promise<boolean> {
  if (!text) return false;
  // Where the card's closing gives the focus back: the button pressed, before
  // a wait leaves it disabled.
  const opener = typeof document !== "undefined" && document.activeElement instanceof HTMLElement
    && document.activeElement !== document.body ? document.activeElement : null;
  if (await writeText(text)) return true;
  if (ways.further && await ways.further(text).catch(() => false)) return true;
  if (typeof document === "undefined") return false;
  try {
    if (ways.byHand) await ways.byHand(text, opener);
    else showTextToCopy(text, opener);
    return true;
  } catch {
    return false;
  }
}

async function writeText(text: string): Promise<boolean> {
  if (typeof navigator !== "undefined" && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      // The hidden text box below.
    }
  }
  if (typeof document === "undefined") return false;
  // A page without the keys goes on to the next way: the box's focus would
  // take them — WebKit makes a page's web view the window's first responder
  // as its box is chosen — and its copy is refused anyway, with no press of
  // its own (2026-11-24, the Mac app: a tab's "링크 복사" left the keys in the
  // shown page, not on the tab).
  if (typeof document.hasFocus === "function" && !document.hasFocus()) return false;
  const previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
  const box = document.createElement("textarea");
  box.value = text;
  box.setAttribute("readonly", "true");
  box.style.position = "fixed";
  box.style.insetBlockStart = "0";
  box.style.insetInlineStart = "-9999px";
  box.style.opacity = "0";
  ground().append(box);
  box.select();
  try {
    return document.execCommand("copy");
  } catch {
    return false;
  } finally {
    box.remove();
    previousFocus?.focus({ preventScroll: true });
  }
}

let shown: { close(): void } | null = null;

/**
 * Text the clipboard didn't take: a 300px card across the window's middle,
 * its foot at the window's half height, with the text selected in a
 * three-line field and the app's words under it. Escape or a press outside
 * closes it — only it, not a window under it — and the focus goes back to
 * the opener.
 */
export function showTextToCopy(text: string, opener: HTMLElement | null = null): void {
  if (typeof document === "undefined") return;
  shown?.close();
  const hint = ways.hint?.() ?? "";
  const card = document.createElement("div");
  card.setAttribute("role", "dialog");
  if (hint) card.setAttribute("aria-label", hint);
  card.dataset.copyByHandCard = "";
  Object.assign(card.style, {
    position: "fixed", insetBlockStart: "50%", insetInline: "0", marginInline: "auto", transform: "translateY(-100%)",
    width: "300px", maxWidth: "calc(100vw - 24px)", boxSizing: "border-box", padding: "8px", borderRadius: "10px",
    background: "var(--copy-by-hand-card)", boxShadow: "var(--copy-by-hand-shadow)", zIndex: "2147483000",
  } satisfies Partial<CSSStyleDeclaration>);
  const fieldBox = document.createElement("div");
  Object.assign(fieldBox.style, { padding: "4px 10px", borderRadius: "6px", background: "var(--copy-by-hand-field)" });
  const field = document.createElement("textarea");
  field.readOnly = true;
  field.value = text;
  field.rows = 3;
  field.dataset.copyByHand = "";
  if (hint) field.setAttribute("aria-label", hint);
  Object.assign(field.style, {
    display: "block", width: "100%", height: "60px", margin: "0", padding: "0", border: "0", outline: "none",
    background: "transparent", color: "var(--copy-by-hand-text)", font: "inherit", fontSize: "12px", lineHeight: "20px",
    resize: "none", overflowWrap: "anywhere",
  });
  field.addEventListener("focus", () => {
    field.select();
    fieldBox.style.boxShadow = "var(--copy-by-hand-ring)";
  });
  field.addEventListener("blur", () => { fieldBox.style.boxShadow = ""; });
  fieldBox.append(field);
  card.append(fieldBox);
  if (hint) {
    const words = document.createElement("div");
    words.textContent = hint;
    Object.assign(words.style, { marginBlockStart: "6px", color: "var(--copy-by-hand-hint)", fontSize: "12px", lineHeight: "16px" });
    card.append(words);
  }

  const close = () => {
    if (shown !== handle) return;
    shown = null;
    document.removeEventListener("keydown", onKey, true);
    document.removeEventListener("pointerdown", onPress, true);
    const hadFocus = card.contains(document.activeElement);
    card.remove();
    if (hadFocus && opener?.isConnected) opener.focus({ preventScroll: true });
  };
  // Escape and a press outside reach the card first and go no further: a
  // window under it, which closes on them too, stays open (the press's own
  // mouse events don't follow a pointer press held back).
  const onKey = (event: KeyboardEvent) => {
    if (!fieldEscape(event)) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    close();
  };
  const onPress = (event: PointerEvent) => {
    if (event.target instanceof Node && card.contains(event.target)) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    close();
  };
  const handle = { close };
  shown = handle;
  document.addEventListener("keydown", onKey, true);
  document.addEventListener("pointerdown", onPress, true);
  ground().append(card);
  // The text comes selected: copying is one key away.
  field.focus({ preventScroll: true });
  field.select();
}

/** The text on the clipboard, read the one way the screens read it (a menu's
 * "붙여넣기"); "" where the browser gives none — over plain http on the
 * local network, where it is missing, or where it is refused. */
export async function clipboardText(): Promise<string> {
  if (typeof navigator === "undefined" || !navigator.clipboard?.readText) return "";
  return readClipboard(() => navigator.clipboard.readText()).catch(() => "");
}
