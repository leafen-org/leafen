import { type RefObject, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { routeInfoFromPath } from "@/lib/router";
import { askBeforeScreenGoes } from "@/lib/screenLeaveAsks";
import { losesTab } from "../../../../shared-web/src/tabRest";

// What a page plugin's frame holds that goes with it. A plugin says so itself
// (setUnsaved), as a file's window does (AppFileOpener): then Leafen asks
// before a new version opens over it, the person goes to another page, the
// panel it is in is closed or the tab is. One that never says is asked for
// nothing, but the line that offers the new version tells what goes: words the
// person typed that stand in a field there still (internal/appframe/typed.go).

type Held = { place: string; mayGo: () => Promise<boolean> | null };
const open = new Set<Held>();

/** What closing a place of a plugin's waits for (its side panel, its import window): null to close at once, else whether it may. */
export function appPlaceMayGo(place: string): Promise<boolean> | null {
  for (const held of open) if (held.place === place) return held.mayGo();
  return null;
}

/** Whether a move takes down what stands on a page: another page, or another way to one. */
function leavesPage(from: string, to: string) {
  const at = (address: string) => {
    const url = new URL(address, window.location.origin), info = routeInfoFromPath(url.pathname);
    // A plugin's own places are one screen (AppHost).
    return info.kind === "app" ? `app/${info.slug}` : url.pathname;
  };
  return at(from) !== at(to);
}

export type AppUnsaved = {
  /** The plugin's word: setUnsaved's call. */
  tell(params: Record<string, unknown>): null;
  /** A frame opened anew holds nothing yet. */
  fresh(): void;
  /** Whether something would go with the frame, by the plugin's word or by what was typed in it. */
  loses: boolean;
  /** Asks before the frame opens anew, where the plugin said it holds something; true when it may. */
  mayRefresh(): Promise<boolean>;
};

/** What the plugin's frame in `place` holds; `asks` is false where the place asks by itself. */
export function useAppUnsaved(frame: RefObject<HTMLIFrameElement | null>, place: string, asks = true): AppUnsaved {
  const { t } = useTranslation("common");
  // The plugin's last word, null until it says any: once it does, what is typed counts for nothing beside it.
  const [said, setSaid] = useState<boolean | null>(null);
  const [typed, setTyped] = useState(false);
  const saidNow = useRef<boolean | null>(null);
  const words = useRef(t);
  words.current = t;
  useLayoutEffect(() => {
    const heard = (event: MessageEvent) => {
      const data = event.data as { leafen?: unknown; holds?: unknown } | null;
      if (data?.leafen === "typed" && event.source !== null && event.source === frame.current?.contentWindow) setTyped(data.holds === true);
    };
    window.addEventListener("message", heard);
    return () => window.removeEventListener("message", heard);
  }, [frame]);
  const ask = useCallback((what: "leave" | "refresh") => confirmAction({
    message: words.current(`appPlace.${what}Unsaved`), detail: words.current("appPlace.leaveUnsavedDetail"),
    confirmLabel: words.current(`appPlace.${what}WithoutSaving`), danger: true, opener: frame.current,
  }), [frame]);
  useEffect(() => {
    if (!asks) return undefined;
    const holds = () => saidNow.current === true;
    // Let go, it isn't asked of again as its screen goes.
    const letGo = async () => {
      const go = await ask("leave");
      if (go) saidNow.current = false;
      return go;
    };
    const unload = (event: BeforeUnloadEvent) => {
      if (!holds()) return;
      event.preventDefault();
      event.returnValue = "";
    };
    window.addEventListener("beforeunload", unload);
    const known = losesTab(holds);
    const leaving = askBeforeScreenGoes({ holds, ask: letGo, leaves: leavesPage });
    const held: Held = { place, mayGo: () => holds() ? letGo() : null };
    open.add(held);
    return () => {
      window.removeEventListener("beforeunload", unload);
      known();
      leaving();
      open.delete(held);
    };
  }, [ask, asks, place]);
  const loses = said ?? typed;
  return useMemo(() => ({
    tell: (params) => {
      saidNow.current = params.unsaved === true;
      setSaid(saidNow.current);
      return null;
    },
    fresh: () => {
      saidNow.current = null;
      setSaid(null);
      setTyped(false);
    },
    loses,
    mayRefresh: async () => saidNow.current !== true || await ask("refresh"),
  }), [ask, loses]);
}
