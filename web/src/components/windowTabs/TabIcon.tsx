import { useEffect, useState } from "react";

// How long after a try an icon that didn't come is asked for again, longer each time: its server doesn't answer.
const AGAIN_MS = [2_000, 5_000, 15_000, 60_000];

/** A tab's icon, from its server: one that doesn't come leaves its place empty and is asked for again till it does. */
export function TabIcon({ src, className }: { src: string; className?: string }) {
  const [tried, setTried] = useState({ src, times: 0, failed: false });
  const now = tried.src === src ? tried : { src, times: 0, failed: false };
  useEffect(() => {
    if (!now.failed) return;
    const again = window.setTimeout(() => setTried({ src, times: now.times + 1, failed: false }), AGAIN_MS[Math.min(now.times, AGAIN_MS.length - 1)]);
    return () => window.clearTimeout(again);
  }, [now.failed, now.times, src]);
  return <img key={now.times} className={className} src={src} alt="" draggable={false}
    style={now.failed ? { visibility: "hidden" } : undefined} onError={() => setTried({ src, times: now.times, failed: true })} />;
}
