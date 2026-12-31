import { useCallback, useRef, useState } from "react";
import { appPlaceMayGo } from "./useAppUnsaved";

/** The app in the panel beside a page, by its id: closed, or another opened there, once the person lets go what it holds unsaved. */
export function useAppPanel(): [string | null, (next: string | null) => void] {
  const [panel, setPanel] = useState<string | null>(null);
  const shown = useRef(panel);
  shown.current = panel;
  return [panel, useCallback((next: string | null) => {
    const waits = next === shown.current ? null : appPlaceMayGo("sidePanel");
    if (waits) void waits.then((go) => { if (go) setPanel(next); });
    else setPanel(next);
  }, [])];
}
