import { useEffect } from "react";
import { useServiceAnswers } from "@/lib/serverServices";
import { onWindowReturn } from "@/lib/windowReturn";
import type { Session } from "@/types";
import { readDriveLook } from "../../../../shared-web/src/driveLook";
import { readMessengerTheme } from "../../../../shared-web/src/messengerTheme";
import { serverChosenForPage } from "../../../../shared-web/src/serverOrigin";

/**
 * Keeps in this browser how the person has the services drawn before any is
 * opened from the start screen — the drive and the office light or dark, the
 * messenger in its theme: they begin in it, on this browser's first opening
 * too, or after the choice was made on another device (shared-web
 * driveLook.ts, messengerTheme.ts). Read once the screen has nothing else to
 * do, and again as the window comes back. In the app's own window, whose page
 * isn't the server's, nothing kept here is read there, so nothing is asked.
 */
export function useServiceLooksAhead(session: Session): void {
  const drive = useServiceAnswers("drive");
  const messenger = useServiceAnswers("messenger");
  useEffect(() => {
    if ((!drive && !messenger) || serverChosenForPage()) return undefined;
    const controller = new AbortController();
    const read = () => {
      if (drive) void readDriveLook(session, controller.signal).catch(() => undefined);
      if (messenger) void readMessengerTheme(session, controller.signal).catch(() => undefined);
    };
    const waits = window.requestIdleCallback ? window.requestIdleCallback(read, { timeout: 2_000 }) : window.setTimeout(read, 500);
    const stop = onWindowReturn(read);
    return () => {
      if (window.cancelIdleCallback) window.cancelIdleCallback(waits);
      else window.clearTimeout(waits);
      stop();
      controller.abort();
    };
  }, [session, drive, messenger]);
}
