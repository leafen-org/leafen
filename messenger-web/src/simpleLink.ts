// "Show simple links" (Preferences › Advanced, on by default, as Slack's): a
// link from outside pasted alone into the box stands as a chip — a link mark
// and the address without https:// and www., a long path's middle as …
// — and is the address itself wherever its words go: sent, copied, cut, put
// in code (wordsIn).
import { prefNow } from "./myPrefs";

/** An address said short: "example.com/some/…/page?with=query". */
export function simpleAddress(address: string): string {
  try {
    const url = new URL(address);
    const parts = url.pathname.split("/").filter(Boolean);
    const path = parts.length > 2 ? `/${parts[0]}/…/${parts[parts.length - 1]}` : url.pathname.replace(/\/$/, "");
    return `${url.host.replace(/^www\./, "")}${path}${url.search}${url.hash}`;
  } catch {
    return address;
  }
}

const escaped = (words: string) => words.replace(/[&<>"]/g, (one) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[one]!);

/** The chip a pasted address becomes, or null when it stays words. */
export function pastedLink(pasted: string): string | null {
  const address = pasted.trim();
  if (!/^https?:\/\/\S+$/i.test(address) || prefNow("simple_links") === "false") return null;
  return `<a href="${escaped(address)}" data-simple="1" class="m-simple-link">${escaped(simpleAddress(address))}</a>\u200b`;
}

/** Puts a chip where the caret is, the caret right after it: what is typed
 * next stands against it, as Slack's does — what holds the caret there is
 * nothing in the words (wordsIn). It is one thing to the caret only once it
 * is in: a browser puts what can't be edited on a line of its own. */
export function insertChip(box: HTMLElement, chip: string) {
  document.execCommand("insertHTML", false, chip);
  for (const one of box.querySelectorAll<HTMLElement>("a[data-simple]:not([contenteditable])")) one.contentEditable = "false";
}

/** The words in a part of the box as they are written: a link's chip its
 * whole address, each of the box's lines a line. */
export function wordsIn(node: Node): string {
  if (node.nodeType === Node.TEXT_NODE) return (node.textContent ?? "").replace(/\u200b/g, "");
  if (node instanceof HTMLElement && node.dataset.simple) return node.getAttribute("href") ?? "";
  if (node instanceof HTMLElement && node.tagName === "BR") return node.nextSibling ? "\n" : "";
  let words = "";
  for (const [at, child] of [...node.childNodes].entries()) {
    if (at > 0 && child instanceof HTMLElement && child.dataset.kind) words += "\n";
    words += wordsIn(child);
  }
  return words;
}

/** The words chosen now, as they are written. */
export function chosenWords(): string {
  const selection = window.getSelection();
  return selection?.rangeCount ? wordsIn(selection.getRangeAt(0).cloneContents()) : "";
}

/** Puts the chosen words on the clipboard with each link's chip as its whole
 * address; false where none is among them, and the browser's own copy does. */
export function copyWhole(clipboard: DataTransfer): boolean {
  const selection = window.getSelection();
  if (!selection?.rangeCount) return false;
  const part = selection.getRangeAt(0).cloneContents();
  const chips = [...part.querySelectorAll<HTMLElement>("a[data-simple]")];
  if (chips.length === 0) return false;
  clipboard.setData("text/plain", wordsIn(part));
  for (const chip of chips) {
    const link = document.createElement("a");
    link.href = chip.getAttribute("href") ?? "";
    link.textContent = chip.getAttribute("href") ?? "";
    chip.replaceWith(link);
  }
  const whole = document.createElement("div");
  whole.append(part);
  clipboard.setData("text/html", whole.innerHTML.replace(/\u200b/g, ""));
  return true;
}
