// Going from one of the office's pages to another — a home's file opened or made, a new file from an editor in the
// app's window, an editor's mark back to its home —: the page draws at once what the page it goes to shows first,
// while the browser goes there, as the original's homes and editors go to each other's pages. An editor is a page of
// its own, as its engine keeps to the page it started in. What is drawn goes with the page as it is left, so a way
// back that the browser keeps as it was finds it as it was; a going stopped (the browser's stop, Escape) leaves it at
// once, and one left waiting by the person — they stayed when the browser asked whether to leave — at their next press.
import { useEffect, useMemo, useState } from "react";
import { flushSync } from "react-dom";
import { t } from "./i18n";
import "./going.css";

type Going = "editor" | "home" | null;

/** Draws the page gone to while the browser goes there: `start` while the address is still to come, `go` to it. */
export function useGoing(): { going: Going; start: (to?: Going) => void; stop: () => void; go: (address: string, to?: Going) => void } {
  const [going, setGoing] = useState<Going>(null);
  useEffect(() => {
    if (!going) return;
    const left = () => flushSync(() => setGoing(null));
    const back = (event: PageTransitionEvent) => event.persisted && setGoing(null);
    const stopped = () => setGoing(null);
    const navigation = (window as { navigation?: EventTarget }).navigation;
    window.addEventListener("pagehide", left);
    window.addEventListener("pageshow", back);
    navigation?.addEventListener("navigateerror", stopped);
    return () => {
      window.removeEventListener("pagehide", left);
      window.removeEventListener("pageshow", back);
      navigation?.removeEventListener("navigateerror", stopped);
    };
  }, [going]);
  const ways = useMemo(() => ({
    start: (to: Going = "editor") => setGoing(to),
    stop: () => setGoing(null),
    go: (address: string, to: Going = "editor") => {
      setGoing(to);
      // On the screen first, then gone: the browser starting another page holds this one's next picture back.
      requestAnimationFrame(() => window.setTimeout(() => window.location.assign(address)));
    },
  }), []);
  return { going, ...ways };
}

/** What the page gone to shows first: an editor's head and "Opening…" where its file will be, or a home's colours. */
export function GoingTo({ to, onLeft }: { to: Going; onLeft?: () => void }) {
  // Still here at the person's next press — they stayed: the page is theirs again.
  useEffect(() => {
    if (!onLeft || !to) return;
    const again = () => onLeft();
    window.addEventListener("pointerdown", again, true);
    window.addEventListener("keydown", again, true);
    return () => {
      window.removeEventListener("pointerdown", again, true);
      window.removeEventListener("keydown", again, true);
    };
  }, [onLeft, to]);
  if (to === "home") return <div className="home going" aria-busy="true"><div className="home-head" /></div>;
  if (to !== "editor") return null;
  return (
    <div className="office going" aria-busy="true">
      <header className="office-head" />
      <div />
      <div className="office-body">
        <div className="office-stage">
          <div className="office-message">{t("app.loading")}</div>
        </div>
      </div>
    </div>
  );
}
