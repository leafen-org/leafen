import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { displayDateTime } from "@/lib/displayDate";
import { ReadAgain, ReadFailed } from "@/components/ReadFailed";
import { latestReads } from "@/components/apps/useUsableApps";
import { isServerUnreachable, retryWhenServerMayAnswer } from "@/lib/serverReach";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import { onWindowReturn } from "@/lib/windowReturn";
import { LeafenApiError } from "@/apiTransport";
import type { Session } from "@/types";
import { letGoUndoHold, listUndoHolds, waitUndoHold, type UndoHold } from "@/undoHoldApi";
import { UndoSplitSides, useUndoPlaceName } from "@/components/page/undoSplitWords";
import { SettingRow } from "./AdministratorSettingRows";
import styles from "./AdministratorSettingsPage.module.css";
import own from "./AdministratorHeldUndos.module.css";

/**
 * The moves that failed and have failed going back for about a day, held
 * so their data isn't left split (internal/app/undo_holds.go), at the top
 * of the server's data page while there are any: what, where, why, since
 * when, and where the data would stay split if let go. One of the server's
 * administrators keeps waiting, which changes nothing, or lets it go split
 * after a window that shows where. The inbox's notice of one opens here
 * (part "held-undos"), so where they couldn't be read this says so, with a
 * way to read again, rather than nothing: a page is kept closed while one is
 * held, and an empty place reads as if none were. A notice outlives its
 * move, which may go back by itself meanwhile or be let go by another
 * administrator: the move it was about (`asked`, "" where the notice names
 * none) is then said to be stuck no more, here where the notice led.
 */
export function AdministratorHeldUndos({ session, asked }: { session: Session; asked?: string }) {
  const { t } = useTranslation("serverConsole");
  const [holds, setHolds] = useState<UndoHold[]>([]);
  const [read, setRead] = useState(false);
  const [busy, setBusy] = useState("");
  const [message, setMessage] = useState<{ text: string; failed: boolean } | null>(null);
  const [unread, setUnread] = useState("");
  const [turn, setTurn] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    const turns = latestReads();
    let stopRetry: (() => void) | null = null;
    const readHolds = () => {
      const latest = turns();
      void listUndoHolds(session, controller.signal).then(({ items }) => {
        stopRetry?.();
        stopRetry = null;
        if (controller.signal.aborted || !latest()) return;
        setHolds(items);
        setRead(true);
        setUnread("");
      }, (cause: unknown) => {
        if (controller.signal.aborted || !latest()) return;
        setUnread(settingsErrorMessage(cause, t("heldUndos.readFailed")));
        if (isServerUnreachable(cause)) stopRetry ??= retryWhenServerMayAnswer(readHolds);
      });
    };
    readHolds();
    const stopReturn = onWindowReturn(readHolds);
    return () => {
      controller.abort();
      stopRetry?.();
      stopReturn();
    };
  }, [session, t, turn]);

  // A press here says how it went in its own words.
  const ended = read && !unread && !message && asked !== undefined && (asked ? !holds.some((hold) => hold.jobId === asked) : holds.length === 0);
  if (holds.length === 0 && !message && !unread && !ended) return null;
  const readAgain = () => {
    setUnread("");
    setTurn((value) => value + 1);
  };

  const answer = async (hold: UndoHold, action: "wait" | "let-go") => {
    setBusy(`${action}:${hold.jobId}`);
    setMessage(null);
    try {
      if (action === "wait") await waitUndoHold(session, hold.jobId);
      else await letGoUndoHold(session, hold.jobId);
      setMessage({ text: t(action === "wait" ? "heldUndos.waitingSaved" : "heldUndos.letGoDone"), failed: false });
    } catch (error) {
      const gone = error instanceof LeafenApiError && error.status === 404;
      setMessage({ text: t(gone ? "heldUndos.gone" : "heldUndos.failed"), failed: !gone });
    } finally {
      setBusy("");
      setTurn((value) => value + 1);
    }
  };

  const letGo = async (hold: UndoHold, opener: HTMLElement) => {
    const yes = await confirmAction({
      message: t("heldUndos.confirm.title"),
      detail: t("heldUndos.confirm.detail"),
      box: <UndoSplitSides split={hold.split} />,
      confirmLabel: t("heldUndos.letGo"),
      cancelLabel: t("heldUndos.confirm.cancel"),
      danger: "filled",
      roomy: true,
      opener,
    });
    if (yes) await answer(hold, "let-go");
  };

  return (
    <section className={styles.section} aria-labelledby="administrator-held-undos-title" data-held-undos data-settings-part="held-undos">
      <div id="administrator-held-undos-title" className={styles.sectionTitle}>{t("heldUndos.title")}</div>
      {ended ? <p className={`${styles.settingNote} ${own.lead}`} role="status" data-held-undo-ended>{t("heldUndos.ended")}</p> : null}
      {holds.length || message ? <p className={`${styles.settingNote} ${own.lead}`}>{t("heldUndos.meta")}</p> : null}
      <div className={styles.settingRows}>
        {holds.map((hold) => (
          <HeldUndoRow key={hold.jobId} hold={hold} busy={busy} onReadAgain={readAgain}
            onWait={() => void answer(hold, "wait")} onLetGo={(opener) => void letGo(hold, opener)} />
        ))}
        {message ? <p className={message.failed ? styles.errorText : styles.settingNote}
          role={message.failed ? "alert" : "status"} data-held-undos-message>{message.text}</p> : null}
        {unread ? <ReadFailed message={unread} onRetry={readAgain} /> : null}
      </div>
    </section>
  );
}

/** A held move. One whose split couldn't be read says so in the split's place, and isn't let go: the window asking couldn't show what stays where. */
function HeldUndoRow({ hold, busy, onWait, onLetGo, onReadAgain }: {
  hold: UndoHold; busy: string; onWait(): void; onLetGo(opener: HTMLElement): void; onReadAgain(): void;
}) {
  const { t } = useTranslation("serverConsole");
  const name = useUndoPlaceName();
  const what = hold.splitUnread ? t("heldUndos.whatUnread", { page: name(hold.page) })
    : t(hold.kind === "page-workspace-move" ? "heldUndos.whatWorkspaceMove" : "heldUndos.whatBlockMove",
      { page: name(hold.page), to: name(hold.split.away) });
  const why = t(hold.reason.endsWith("_CONFLICT") ? "heldUndos.whyConflict"
    : hold.reason.endsWith("_ACCESS_LOST") ? "heldUndos.whyAccess" : "heldUndos.whyFailed");
  return (
    <SettingRow title={what} data-held-undo={hold.jobId}
      description={<>
        {t("heldUndos.since", { since: displayDateTime(new Date(hold.heldSince).toISOString()), count: hold.failures })}
        <br />{why}{hold.reference ? <><br />{t("backup.reference")} <code className={own.reference}>{hold.reference}</code></> : null}
        {hold.splitUnread ? (
          <span className={`${styles.errorText} ${own.unread}`} role="alert" data-held-undo-unread>{t("heldUndos.splitUnread")} <ReadAgain onRetry={onReadAgain} /></span>
        ) : (
          <span className={own.split}><span className={own.splitTitle}>{t("heldUndos.splitTitle")}</span><UndoSplitSides split={hold.split} /></span>
        )}
        {hold.waitingAt ? <span className={own.waiting} data-held-undo-waiting>{t(hold.waitingBy ? "heldUndos.waitingBy" : "heldUndos.waiting",
          { name: hold.waitingBy, at: displayDateTime(new Date(hold.waitingAt).toISOString()) })}</span> : null}
      </>}>
      <span className={`${styles.settingEnd} ${own.actions}`}>
        <button type="button" className={styles.secondaryButton} disabled={Boolean(busy)} onClick={onWait} data-held-undo-wait>
          {t("heldUndos.keepWaiting")}
        </button>
        <button type="button" className={`${styles.secondaryButton} ${own.letGo}`} disabled={Boolean(busy) || hold.splitUnread}
          onClick={(event) => onLetGo(event.currentTarget)} data-held-undo-let-go>
          {t("heldUndos.letGo")}
        </button>
      </span>
    </SettingRow>
  );
}
