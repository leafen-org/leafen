import { type RefObject, useLayoutEffect, useRef } from "react";
import type { AppSession } from "@/appPlatformWire.generated";
import { onAppsChanged } from "@/lib/appsChangedEvents";
import type { Session } from "@/types";
import { narrowing } from "../../../../shared-web/src/narrowing";
import { latestReads, readUsableApps } from "./useUsableApps";

/**
 * What a plugin's screen reaches outside by itself — its direct addresses,
 * its peer connections — ends in the open screen as strict mode comes on, the
 * plugin is stopped or it is taken from the person: the list of apps says how
 * it stands, read again each time apps change (appsChangedEvents.ts), and the
 * screen's page narrows itself, with what the person wrote in it kept
 * (shared-web narrowing.ts, internal/app/app_platform_frame_ways.go). One
 * that can't is told so in its window (`{ leafen: "reopens" }`) and then
 * opened anew by `reopen`. Only a list the server answered counts.
 */
export function useAppWays(session: Session | null | undefined, app: AppSession | null, frame: RefObject<HTMLIFrameElement | null>, generation: number,
  reopen: () => void) {
  const latest = useRef({ session, reopen });
  latest.current = { session, reopen };
  useLayoutEffect(() => {
    const target = frame.current, opened = app?.ways;
    if (!app || !opened || !target) return undefined;
    const reach = (direct: boolean, webrtc: boolean) => ({ rules: opened.shut, direct: direct ? ["its own"] : [], webrtc });
    const narrows = narrowing(target, reach(opened.direct, opened.webrtc), {
      retell: () => { if (narrows.leaves()) target.contentWindow?.postMessage({ leafen: "reopens" }, "*"); },
      reopen: () => latest.current.reopen(),
    });
    const heard = (event: MessageEvent) => {
      if (event.source !== null && event.source === target.contentWindow && event.data && typeof event.data === "object") narrows.takes(event.data as { leafen?: unknown });
    };
    const turns = latestReads();
    const read = () => {
      const person = latest.current.session;
      if (!person) return;
      const mine = turns();
      readUsableApps(person).then((apps) => {
        if (!mine()) return;
        const now = apps.find((listed) => listed.installId === app.installId && listed.tenancyKey === app.tenancyKey);
        narrows.hear(reach(now?.direct === true, now !== undefined && opened.webrtc));
      }, () => undefined);
    };
    window.addEventListener("message", heard);
    const stop = onAppsChanged(read);
    // What changed between its opening and now.
    read();
    return () => {
      narrows.end();
      window.removeEventListener("message", heard);
      stop();
    };
    // The frame is the app's for as long as it is this one.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [app, generation]);
}
