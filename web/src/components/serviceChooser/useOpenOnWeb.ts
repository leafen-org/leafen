import { useCallback, useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { openInBrowserSignedIn, serverPagesPath } from "@/lib/desktopBrowserOpen";
import { unsentHere } from "@/lib/unsentHere";
import type { NativePageMutationBrowser } from "@/lib/nativePageMutationBrowser";
import { PAGES_PATH } from "@/lib/pagesEntrance";
import { useProductToast } from "@/lib/productToast";
import { noteServerAnswered, serverAnswersNow, serverAway } from "@/lib/serverAnswers";
import type { Session } from "@/types";

// Nothing is unsent only once it read so twice, this far apart: what was
// just typed reaches the device's copy a moment after the key.
const LOOK_AGAIN_MS = 250;
// A send that takes longer than this says it is being waited for.
const SAY_SENDING_MS = 400;
// What waits for the server to answer again is sent this often while a press
// waits on it, rather than at the pages' own pace (30 s, lib/serverReach.ts).
const SEND_AGAIN_MS = 2_000;

type SendingOutbox = Pick<NativePageMutationBrowser<unknown>, "readPendingCount" | "replay">;

const wait = (ms: number) => new Promise<void>((resolve) => { window.setTimeout(resolve, ms); });

/** Saves what a field is still being given, as leaving it does; a page's text goes as it is typed. */
function leaveField(): void {
  const field = document.activeElement;
  if (field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement) field.blur();
}

/**
 * "웹으로 열기" from the Mac and Windows app's window: opens a place of its server's in
 * this computer's browser, signed in as the window is, once every change
 * the window holds has reached the server — the window and the browser each
 * keep their own copies, so one left unsent here would be missing there.
 * Meanwhile a line says so, with the way to stop; a server that doesn't
 * answer is asked again every two seconds, and takes them once it does.
 * `place` is read as the browser opens. Says whether it opened, null while
 * an earlier press still waits or once stopped; a failure is for who asked
 * to say.
 */
export function useOpenOnWeb(session: Session, outbox: SendingOutbox) {
  const { t } = useTranslation("desktopLanding");
  const { notify, dismissMessage } = useProductToast();
  const opening = useRef<{ stopped: boolean } | null>(null);
  useEffect(() => () => { if (opening.current) opening.current.stopped = true; }, []);
  return useCallback(async (place: () => string): Promise<boolean | null> => {
    if (opening.current) return null;
    const mine = { stopped: false };
    opening.current = mine;
    leaveField();
    let said = "";
    const say = (message: string) => {
      if (said === message) return;
      if (said) dismissMessage(said);
      said = message;
      if (message) notify(message, "default", { label: t("sendingStop"), onClick: () => { mine.stopped = true; } }, undefined, undefined, undefined, true);
    };
    try {
      const pressed = Date.now();
      let sentAt = pressed;
      for (let clear = 0; clear < 2;) {
        const { waiting } = await unsentHere(session, outbox).catch(() => ({ waiting: 1 }));
        clear = waiting > 0 ? 0 : clear + 1;
        if (waiting > 0 && Date.now() - pressed > SAY_SENDING_MS) say(t(serverAway() ? "sendingAway" : "sendingFirst"));
        if (waiting > 0 && Date.now() - sentAt > SEND_AGAIN_MS) {
          sentAt = Date.now();
          if (await serverAnswersNow()) {
            noteServerAnswered();
            await Promise.race([outbox.replay().catch(() => undefined), wait(SEND_AGAIN_MS)]);
          }
        }
        if (clear < 2) await wait(LOOK_AGAIN_MS);
        if (mine.stopped) return null;
      }
      const path = place();
      // A company's server of a version before the chooser starts its pages at its root.
      const open = path === PAGES_PATH ? await serverPagesPath().catch(() => path) : path;
      await openInBrowserSignedIn(session, open);
      return true;
    } catch {
      return false;
    } finally {
      say("");
      opening.current = null;
    }
  }, [dismissMessage, notify, outbox, session, t]);
}
