import { useEffect, useMemo, useState } from "react";
import { frameReveal } from "../../../../shared-web/src/frameReveal";

// An app's page starts in its own default colors and learns Leafen's theme
// when its channel opens, so until then a dark Leafen showed a white frame
// (2026-11-05, on a busy machine for seconds). The frame stays unseen until
// the app has had its theme; a page that opens no channel shows soon after
// it loads (shared-web frameReveal.ts).
export function useAppFrameReveal(frame: string) {
  const [shown, setShown] = useState("");
  const reveal = useMemo(() => frameReveal(() => setShown(frame)), [frame]);
  useEffect(() => reveal.stop, [reveal]);
  return {
    // Unseen by its opacity alone: a frame first laid out hidden or out of
    // reach of presses (visibility, pointer-events) never scrolled by a finger
    // in an iPhone's Safari, until its page was laid out anew (2026-11-14, the
    // drive's screen in Leafen's page; its full window scrolled). Its box
    // takes the presses while it opens (AppFrameBox).
    frameStyle: shown === frame ? undefined : { opacity: 0 },
    /** The frame is still unseen: its box says the app is opening (AppFrameBox). */
    waiting: shown !== frame,
    onChannelReady: reveal.ready,
    /** The frame said hello: its channel, not its load, decides when it shows. */
    onChannelOpened: reveal.opened,
    onFrameLoad: reveal.loaded,
  };
}
