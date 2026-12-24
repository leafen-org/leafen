import { useEffect, useState } from "react";
import { FileBlank, MoreAppsIcon } from "@/icons/leafen";
import { isStartTab, type WindowTab } from "@/lib/windowTabs/tabs";

// How long after a try an icon that didn't come is asked for again, longer each time: its server doesn't answer.
const AGAIN_MS = [2_000, 5_000, 15_000, 60_000];

/**
 * A tab's icon, never missing: where the row is full it is all a tab has,
 * and one without showed nothing, not even that it was there. The start
 * screen has the mark its button has; a page whose app's icon hasn't come —
 * not said yet, or its server not answering, which is asked again till it
 * does — an empty page's.
 */
export function TabIcon({ tab, className }: { tab: Pick<WindowTab, "address" | "icon">; className?: string }) {
  const src = tab.icon;
  const [tried, setTried] = useState({ src, times: 0, failed: false });
  const now = tried.src === src ? tried : { src, times: 0, failed: false };
  useEffect(() => {
    if (!now.failed) return;
    const again = window.setTimeout(() => setTried({ src, times: now.times + 1, failed: false }), AGAIN_MS[Math.min(now.times, AGAIN_MS.length - 1)]);
    return () => window.clearTimeout(again);
  }, [now.failed, now.times, src]);
  if (isStartTab(tab)) return <MoreAppsIcon className={className} data-tab-mark="start" aria-hidden="true" />;
  if (!src || now.failed) return <FileBlank className={className} data-tab-mark="page" aria-hidden="true" />;
  return <img key={now.times} className={className} src={src} alt="" draggable={false} onError={() => setTried({ src, times: now.times, failed: true })} />;
}
