import { useEffect, useRef, useState } from "react";
import { request } from "@/apiTransport";
import { appPlatformErrorCodes, appPlatformOperations, type AppHTMLFrame } from "@/appPlatformWire.generated";
import { bringInErrorCodes } from "@/bringInWire.generated";
import type { Session } from "@/types";
import { errorField } from "@/lib/errorField";
import { htmlFrameKept, type HtmlFrameKept } from "@/lib/htmlFrameKept";
import type { PublicFileUrl } from "@/lib/publicFileUrls";
import { serverPath } from "@/lib/serverOrigin";
import { fileWaitsForServer, retryWhenServerMayAnswer, triesInRow } from "@/lib/serverReach";
import { onSharingSecurityChanged } from "@/lib/sharingSecurityEvents";
import { askAgain, standingOf, type Asking } from "../../../../shared-web/src/serverBack";

/**
 * An uploaded HTML file's frame once it may be drawn: its ticketed address,
 * what the file keeps (lib/htmlFrameKept.ts), what the first of its scripts to
 * stop on an error said, what to do once the file loads its frame again, and
 * as its page came, or didn't.
 */
export type HtmlFrameReady = {
  kind: "ready"; url: string; kept: HtmlFrameKept; stopped?: string; onStopped: (words: string) => void; again: () => void; came: () => void; missed: () => void;
};

/** Where an uploaded HTML file's frame is, or why there is none. */
export type HtmlFrameState = { kind: "loading" } | HtmlFrameReady | { kind: "off" } | { kind: "shut" } | { kind: "failed" } | { kind: "away" } | { kind: "signedOut" };

// A file that loads its frame again without end asks the server no oftener than this.
const AGAIN_MS = 1_000;
// How often in a row its page is asked for again where the server answers and yet it doesn't come: something on this device may keep it from coming.
const MOST_MISSED = 3;
const HEALTH_PATH = "/api/leafen/v1/health";

/**
 * An uploaded HTML file's frame, for its embed and its preview window: a
 * one-time ticket the server opens in a frame with no origin — no bridge and
 * none of Leafen's data — asked of the file's route by a person, or of the
 * public route on a published page. It is asked again as `asked` grows. What the
 * file keeps is that person's in that block, a visitor's while the window is open.
 */
export function useHtmlFrame(fileId: string, blockId: string, session: Session | null | undefined, publicFileUrl: PublicFileUrl | null, asked = 0): HtmlFrameState {
  const [state, setState] = useState<HtmlFrameState>({ kind: "loading" });
  // User HTML switched off or on in the settings window over this page takes
  // effect here at once, not at the next opening; another switch there
  // leaves a running frame as it is.
  const [policyGeneration, setPolicyGeneration] = useState(0);
  const [drawn, setDrawn] = useState(0);
  const tries = useRef(triesInRow()), missedInRow = useRef(0);
  const shown = useRef(state.kind);
  shown.current = state.kind;
  useEffect(() => onSharingSecurityChanged(({ userHtml }) => {
    if (userHtml === (shown.current !== "off")) return;
    setPolicyGeneration((n) => n + 1);
  }), []);

  useEffect(() => {
    if (!fileId || (!session && !publicFileUrl)) {
      setState({ kind: fileId ? "signedOut" : "failed" });
      return undefined;
    }
    let live = true, waiting = 0, stopWaiting = () => {};
    let asking: Asking | undefined;
    const began = Date.now();
    // Its page dropped on its way: waited for, and drawn once the server answers.
    const missed = () => {
      if (!live) return;
      if ((missedInRow.current += 1) > MOST_MISSED) return setState({ kind: "failed" });
      setState({ kind: "away" });
      asking = askAgain(async () => {
        if ((await standingOf(serverPath(HEALTH_PATH))) === "away") return false;
        if (live) setDrawn((n) => n + 1);
        return true;
      });
    };
    // One that waits for the server goes on saying so while it is asked for again.
    setState((now) => now.kind === "away" ? now : { kind: "loading" });
    // A published page asks its own public route; a person, the file's.
    const issue = publicFileUrl
      ? fetch(`${publicFileUrl(fileId)}/html-frame`).then(async (response) => {
        const body = await response.json().catch(() => null) as (AppHTMLFrame & { error?: { code?: string } }) | null;
        if (!response.ok) throw new Error(body?.error?.code ?? "failed");
        return body as AppHTMLFrame;
      })
      : request<AppHTMLFrame>(appPlatformOperations.htmlFrame.path.replace("{id}", encodeURIComponent(fileId)),
        { method: appPlatformOperations.htmlFrame.method }, session!);
    Promise.all([issue, htmlFrameKept(publicFileUrl ? "" : session!.user.id, blockId, fileId)]).then(
      ([frame, kept]) => {
        if (!live) return;
        const onStopped = (stopped: string) => {
          if (live) setState((now) => (now.kind === "ready" ? { ...now, stopped } : now));
        };
        const again = () => {
          if (!live) return;
          window.clearTimeout(waiting);
          waiting = window.setTimeout(() => setDrawn((n) => n + 1), Math.max(0, began + AGAIN_MS - Date.now()));
        };
        const came = () => { missedInRow.current = 0; };
        setState({ kind: "ready", url: serverPath(frame.frameUrl), kept, onStopped, again, came, missed });
      },
      async (failure: unknown) => {
        const waits = await fileWaitsForServer(failure);
        if (!live) return;
        if (waits) {
          setState({ kind: "away" });
          stopWaiting = retryWhenServerMayAnswer(() => setDrawn((n) => n + 1), tries.current);
          return;
        }
        // A published page's own fetch, dropped alone though the server answers.
        if (failure instanceof TypeError) return missed();
        const code = failure instanceof Error ? failure.message : "";
        const refused = code === appPlatformErrorCodes.htmlOff || errorField(failure, "code") === appPlatformErrorCodes.htmlOff;
        // One that came in with an import and nobody here opened yet (held_things_html.go).
        const shut = code === bringInErrorCodes.heldShut || errorField(failure, "code") === bringInErrorCodes.heldShut;
        setState({ kind: refused ? "off" : shut ? "shut" : "failed" });
      },
    );
    return () => {
      live = false;
      stopWaiting();
      window.clearTimeout(waiting);
      asking?.stop();
    };
  }, [session, fileId, blockId, publicFileUrl, policyGeneration, drawn, asked]);

  return state;
}
