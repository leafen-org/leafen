import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { layerOpenOver } from "@/lib/overlayLayer";

/** Marks the band across the top of the app (AppShell). */
const APP_BAND_ATTRIBUTE = "data-app-band";
// How long after a press in the band its answer may still change the band.
const BAND_PRESS_MS = 3000;
// How long the page stays still — nothing pressed, moved, scrolled or typed —
// before a band no longer wanted goes.
const BAND_GOES_STILL_MS = 1500;

/**
 * A band that only advises (a backup off or failing, a security release, an
 * address to move to) comes in and goes with a page: a page once drawn keeps
 * its place, and such a band found after it was drawn
 * waits for the next page, or for the page to be out of sight (2026-11-06:
 * the backup band came a moment after the page and pushed it 40px down, and
 * a press on the page menu landed on nothing; 2026-11-15: it still did on a
 * reload a person only read, with no press to hold it back). It follows at
 * once when the press was in the band itself (its close, its button), and
 * while a window is open over the page (a save in settings takes it away), as
 * nothing on the page is being pressed or read then. A band no longer wanted
 * — what it said is over, as a replica going again — goes once the page has
 * been still for a moment rather than waiting for the next page: one saying
 * replication had stopped stayed up long after it went on again, asking for
 * what there was no need to do. A band saying changes aren't
 * kept is not one of these: it comes at once. `noNextPage`: a screen that is
 * left open with no page after it, as the start screen, has the band come in
 * as it goes, once the screen has been still for a moment.
 */
export function useSteadyBand(notice: ReactNode, pathname: string, { noNextPage = false }: { noNextPage?: boolean } = {}): ReactNode {
  const wanted = Boolean(notice);
  const [shown, setShown] = useState(wanted);
  const wantedRef = useRef(wanted);
  wantedRef.current = wanted;
  // What the band last said, for a band whose going waits.
  const last = useRef<ReactNode>(notice);
  if (notice) last.current = notice;
  // When the person last pressed in the band: what that press does (its close
  // taking the band away) follows at once, and only that.
  const pressedBandAt = useRef(0);
  // When the page was last pressed, pointed at, scrolled or typed in.
  const activeAt = useRef(0);

  useEffect(() => {
    // A press in the band is one with the band above it: looking for the band
    // through the page at each key read a long page whole (2026-12-06: about
    // 22 ms a letter in a page of 30,000 lines at CPU ×2).
    const press = (event: Event) => {
      const target = event.target instanceof Element ? event.target : event.target instanceof Node ? event.target.parentElement : null;
      pressedBandAt.current = target?.closest(`[${APP_BAND_ATTRIBUTE}]`) ? Date.now() : 0;
    };
    const active = () => { activeAt.current = Date.now(); };
    const hidden = () => { if (document.visibilityState === "hidden") setShown(wantedRef.current); };
    const kinds = ["pointerdown", "keydown"] as const;
    const moves = ["pointerdown", "pointermove", "keydown", "wheel", "scroll"] as const;
    for (const kind of kinds) window.addEventListener(kind, press, { capture: true, passive: true });
    for (const kind of moves) window.addEventListener(kind, active, { capture: true, passive: true });
    document.addEventListener("visibilitychange", hidden);
    return () => {
      for (const kind of kinds) window.removeEventListener(kind, press, { capture: true });
      for (const kind of moves) window.removeEventListener(kind, active, { capture: true });
      document.removeEventListener("visibilitychange", hidden);
    };
  }, []);

  useEffect(() => {
    if (wanted === shown) return undefined;
    const page = document.getElementById("app-main-content");
    const fromBand = Date.now() - pressedBandAt.current < BAND_PRESS_MS;
    if (fromBand || document.visibilityState === "hidden" || Boolean(page && layerOpenOver(page))) {
      pressedBandAt.current = 0;
      setShown(wanted);
      return undefined;
    }
    if (wanted && !noNextPage) return undefined;
    // Going: once nothing on the page has been pressed or moved for a moment,
    // so no press lands where the page moved up.
    let timer = 0;
    const look = () => {
      const still = Date.now() - activeAt.current;
      if (still >= BAND_GOES_STILL_MS) setShown(wanted);
      else timer = window.setTimeout(look, BAND_GOES_STILL_MS - still);
    };
    look();
    return () => window.clearTimeout(timer);
  }, [wanted, shown, noNextPage]);

  // A new page is drawn anew, band and all, before it is painted: the band
  // doesn't come a frame after the page it moves down.
  useLayoutEffect(() => {
    setShown(wantedRef.current);
  }, [pathname]);

  if (!shown) return null;
  return notice ?? last.current;
}
