import { useEffect, useState, type ReactNode } from "react";
import { desktopBackground, desktopBackgroundAvailable, type DesktopBackgroundState } from "@/lib/desktopBackground";
import { desktopNetworkProxy, type DesktopNetworkProxyState } from "@/lib/desktopNetworkProxy";
import { DesktopBackground } from "./DesktopBackground";
import { DesktopNetworkProxy } from "./DesktopNetworkProxy";
import { PagesAtLaunchSetting } from "@/components/serviceChooser/pagesAtLaunch";
import { pagesAtLaunch, setPagesAtLaunch } from "@/lib/desktopBrowserOpen";

/**
 * The desktop app's own settings under 이 기기 — 이 컴퓨터 and its network
 * proxy — read together and drawn together, below what the page already
 * shows: each drawn as its own read came moved the one below it down.
 * A part whose read failed is left out, as before. Whether the app's window
 * starts on the pages comes first: the app's preferences over its start
 * screen (DesktopPreferences) have it too.
 */
/** `held`: read now, drawn only once released (what comes above it may still come). */
export function ThisComputerSettings({ held = false }: { held?: boolean } = {}) {
  const shown = desktopBackgroundAvailable();
  const [read, setRead] = useState<ThisComputerRead | null>(null);
  const [pages, setPages] = useState<boolean | null>(null);
  useEffect(() => {
    if (!shown) return undefined;
    let live = true;
    void Promise.all([readThisComputerSettings(), pagesAtLaunch().catch(() => null)]).then(([value, atLaunch]) => {
      if (!live) return;
      setPages(atLaunch);
      setRead(value);
    });
    return () => { live = false; };
  }, [shown]);
  if (!shown || !read || held) return null;
  // A choice shows at the press, and goes back if the app refuses it.
  const startOnPages = (atLaunch: boolean) => {
    setPages(atLaunch);
    void setPagesAtLaunch(atLaunch).then(setPages, () => setPages(!atLaunch));
  };
  return <ThisComputerRows read={read} first={pages !== null ? <PagesAtLaunchSetting on={pages} onChange={startOnPages} /> : null} />;
}

/** This computer's settings as read together; a part whose read failed is null. */
export type ThisComputerRead = { background: DesktopBackgroundState | null; proxy: DesktopNetworkProxyState | null };

/** Reads this computer's settings together, for a screen that draws them with its other parts. */
export async function readThisComputerSettings(): Promise<ThisComputerRead> {
  const [background, proxy] = await Promise.allSettled([desktopBackground.state(), desktopNetworkProxy.state()]);
  return {
    background: background.status === "fulfilled" ? background.value : null,
    proxy: proxy.status === "fulfilled" ? proxy.value : null,
  };
}

/** This computer's settings as read, a part whose read failed left out; `first`, a row before them. */
export function ThisComputerRows({ read, first }: { read: ThisComputerRead; first?: ReactNode }) {
  return (
    <>
      <DesktopBackground initial={read.background} first={first} />
      <DesktopNetworkProxy initial={read.proxy} />
    </>
  );
}
