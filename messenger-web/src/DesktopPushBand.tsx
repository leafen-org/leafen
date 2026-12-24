// The band asking for desktop notifications while the browser hasn't allowed
// them — under the panel beside the rail, its bell, its words and "알림 활성화"
// in a link's color: turning them on subscribes this browser through the
// messenger's own service worker (scope /messenger/), so it is pushed the
// messenger's alone and the documents' subscription stays as it is
// (shared-web/desktopPush.ts). Once the browser has answered the ask, the band
// says so, never the same band again as if nothing were pressed: allowed — a
// check, "지속적으로 소식을 받고 있습니다." and "환경설정 더 보기" to the
// preferences' notifications, where the browser's state shows; refused, or the
// ask closed or never shown, nothing will come, so the bell stays and the line
// says how to allow them, in the address bar's site information. Its ✕ asks
// once more — "정말 그렇게 하시겠어요?", turning them on or "나중에 하기" —,
// and closed then, the asking band stays closed in this browser, the answered
// one for this page alone; refused, or on — by the documents' turning-on too,
// which brings every service's — it doesn't show as the messenger opens. The
// preferences' 데스크톱 알림 asks for them too.
import { useEffect, useState } from "react";

import { inAppWindow } from "@leafen/shared-web/appWindow";
import { readBrowserPushState, signedInPushServer, turnBrowserPushOff, turnBrowserPushOn, type BrowserPushPlace } from "@leafen/shared-web/desktopPush";
import { within } from "@leafen/shared-web/withinTime";

import { bandClearOfCard } from "./earlyCard";
import { EmojiFace } from "./EmojiFace";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import type { Words } from "./words";
import { keep, useKept } from "./kept";

const CLOSED = "push-band";
const inTime = <T,>(work: Promise<T>) => within(work, 10_000, "The browser didn't say who is pushed here.");

/** Where the messenger's pushes come to this browser. */
export const MESSENGER_PUSH: Omit<BrowserPushPlace, "server"> = { scope: "/messenger/", service: "messenger" };

/** Registers the messenger's service worker, which shows its pushes. */
export function registerMessengerWorker() {
  if (typeof navigator !== "undefined" && "serviceWorker" in navigator) {
    void navigator.serviceWorker.register("/messenger/sw.js", { scope: "/messenger/" }).catch(() => undefined);
  }
}

/** Whether this browser is pushed the messenger's notices, and by which
 * turning-on: the messenger's own, or the documents' — which brings every
 * service's, so turning the messenger's on beside it would show each twice. */
export function useMessengerPush() {
  const [state, setState] = useState<"unknown" | "off" | "on" | "documents" | "busy" | "failed" | "denied" | "unsupported">("unknown");
  const place = () => ({ ...MESSENGER_PUSH, server: signedInPushServer() });
  useEffect(() => {
    void (async () => {
      try {
        const own = await readBrowserPushState(place());
        if (own !== "off") return setState(own);
        // The documents' worker, when this browser has one; read by its scope
        // alone, its subscription as it is.
        const others = await inTime(navigator.serviceWorker.getRegistration("/"));
        const root = others && new URL(others.scope).pathname === "/" ? await inTime(others.pushManager.getSubscription()) : null;
        setState(root ? "documents" : "off");
      } catch {
        setState("failed");
      }
    })();
  }, []);
  const turn = (on: boolean) => {
    setState("busy");
    void (on ? turnBrowserPushOn(place()) : turnBrowserPushOff(place())).then(setState, () => setState("failed"));
  };
  return { state, turn };
}

export function DesktopPushBand(props: { t: Words }) {
  const { t } = props;
  const { state, turn } = useMessengerPush();
  // In the Leafen app's window on a computer the app gives the notices
  // itself; the band, asking the browser for its own, isn't shown there.
  const closed = useKept(CLOSED) !== null || inAppWindow();
  // Failed shows only after it was asked to turn on.
  const [asked, setAsked] = useState(false);
  const [shut, setShut] = useState(false);
  // Its ✕ pressed: the band asks whether to go without them.
  const [sure, setSure] = useState(false);
  const answered = asked && state !== "busy" && state !== "failed" && state !== "unknown";
  if (closed || shut) return null;
  if (answered) {
    const allowed = state === "on" || state === "documents";
    return (
      <div className="m-push-band" role="status" ref={bandClearOfCard}>
        <EmojiFace name={allowed ? "white_check_mark" : "bell"} />
        <span>{t(allowed ? "pushBandDone" : "pushBandHowTo")}</span>
        <button type="button" className="m-push-band-turn" onClick={() => broadcast({ type: "open_preferences", section: "notifications" })}>{t("pushBandMore")}</button>
        <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={() => setShut(true)}>
          <I.Close size={20} />
        </button>
      </div>
    );
  }
  if (!(state === "off" || (asked && (state === "busy" || state === "failed")))) return null;
  const turnOn = <button type="button" className="m-push-band-turn" disabled={state === "busy"} onClick={() => (setAsked(true), turn(true))}>{t("pushBandTurnOn")}</button>;
  return (
    <div className="m-push-band" role="status" ref={bandClearOfCard}>
      <EmojiFace name="bell" />
      <span>{t(state === "failed" ? "pushBandFailed" : sure ? "pushBandSure" : "pushBand")}</span>
      {turnOn}
      {sure && <button type="button" className="m-push-band-turn" onClick={() => keep(CLOSED, "1")}>{t("pushBandLater")}</button>}
      <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={() => (sure ? keep(CLOSED, "1") : setSure(true))}>
        <I.Close size={20} />
      </button>
    </div>
  );
}
