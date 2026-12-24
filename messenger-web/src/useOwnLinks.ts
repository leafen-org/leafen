// A link to the messenger's own — a message's, a canvas's, a workflow's —
// pressed anywhere in it goes there here, not to another window; pressed with
// ⌘, ⇧ or Ctrl it opens as any link does.
import { useEffect, useRef } from "react";

import { ownAddress, type Address } from "./address";
import { isReadHere } from "./givenLinks";

export function useOwnLinks(go: (address: Address) => void) {
  const latest = useRef(go);
  latest.current = go;
  useEffect(() => {
    const pressed = (event: MouseEvent) => {
      if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
      const link = event.target instanceof Element ? event.target.closest("a[href]") : null;
      if (!(link instanceof HTMLAnchorElement) || link.hasAttribute("download") || link.isContentEditable) return;
      const address = ownAddress(link.href);
      if (address.kind === "none") return;
      // Another server's canvas or list that isn't read here opens there, as any link does.
      if ((address.kind === "canvas" || address.kind === "list") && address.origin && !isReadHere(address.id)) return;
      event.preventDefault();
      latest.current(address);
    };
    document.addEventListener("click", pressed);
    return () => document.removeEventListener("click", pressed);
  }, []);
}
