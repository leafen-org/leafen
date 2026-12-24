// The places on the left as one stop of the keyboard: the arrows go through
// them, right and left open a folder's and leave it, and a letter goes to
// the next that starts with it.
import { useEffect, useRef, type KeyboardEvent } from "react";
import { aheadKey, backKey } from "@leafen/shared-web/readingSides";

const itemsOf = (tree: HTMLElement) => [...tree.querySelectorAll<HTMLElement>("[role=treeitem]")];

export function useTreeKeys() {
  const tree = useRef<HTMLUListElement>(null);
  const stopAt = (item: HTMLElement | undefined) => {
    if (!tree.current || !item) return;
    for (const other of itemsOf(tree.current)) other.tabIndex = other === item ? 0 : -1;
  };
  // Every item is written out of the keyboard's way, and one put in it: the
  // last the keyboard was on, the page shown, or the first.
  useEffect(() => {
    if (!tree.current) return;
    const items = itemsOf(tree.current);
    if (!items.some((item) => item.tabIndex === 0)) stopAt(items.find((item) => item.getAttribute("aria-current") === "page") ?? items[0]);
  });
  const onKeyDown = (event: KeyboardEvent) => {
    if (!tree.current || event.metaKey || event.ctrlKey || event.altKey) return;
    const items = itemsOf(tree.current);
    const at = items.indexOf(event.target as HTMLElement);
    if (at < 0) return;
    let to: HTMLElement | undefined;
    if (event.key === "ArrowDown") to = items[at + 1];
    else if (event.key === "ArrowUp") to = items[at - 1];
    else if (event.key === "Home") to = items[0];
    else if (event.key === "End") to = items[items.length - 1];
    else if (event.key === backKey()) to = items[at].closest("ul")?.closest("li")?.querySelector<HTMLElement>("[role=treeitem]") ?? undefined;
    else if (event.key === aheadKey()) to = items[at].closest("li")?.querySelector<HTMLElement>(":scope ul [role=treeitem]") ?? undefined;
    else if (event.key.length === 1 && event.key.trim()) {
      const letter = event.key.toLocaleLowerCase();
      to = [...items.slice(at + 1), ...items.slice(0, at)].find((item) => item.textContent?.trim().toLocaleLowerCase().startsWith(letter));
    } else return;
    event.preventDefault();
    // The list on the page hears these keys too, which are the tree's here.
    event.nativeEvent.stopImmediatePropagation();
    to?.focus();
  };
  return { ref: tree, role: "tree" as const, onKeyDown, onFocus: (event: { target: EventTarget }) => event.target instanceof HTMLElement && event.target.matches("[role=treeitem]") && stopAt(event.target) };
}
