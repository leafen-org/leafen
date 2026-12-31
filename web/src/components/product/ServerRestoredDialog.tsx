import { useEffect, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import dialogStyles from "@/components/WorkspaceCreateDialog.module.css";
import {
  onServerRestored,
  readServerDataEpoch,
  restoredQuestionPutOff,
  restoredServerEpoch,
  serverWasRestored,
  setRestoredQuestionShown,
  takeDataEpochAnew,
  takeRestoreChosenHere,
} from "@/lib/dataEpoch";
import { readDataEpochChange, type DataEpochChange } from "@/lib/dataEpochChange";
import { copyText } from "@/lib/copyText";
import { triggerBrowserFileDownload } from "@/lib/browserFileDownload";
import { forgetDevicePageCopies, readChangesLeavingDevice } from "@/lib/deviceSignOutData";
import { tellFilesNotComing } from "@/lib/filesNotComing";
import { imeComposing } from "@/lib/fieldKeyBoundary";
import { activeDateLocale } from "@/lib/i18n";
import { localFirstProductCache as recordCache } from "@/lib/localFirstProductCache";
import type { NativePageMutationBrowser } from "@/lib/nativePageMutationBrowser";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { awaitedServerBack, openRestoredAfresh, restoredAfterOpening } from "@/lib/restoredPlace";
import type { PageHere } from "@/lib/pagesHere";
import { logProductError } from "@/lib/safeErrorLog";
import { useAfterTyping } from "@/lib/typingHold";
import type { Session } from "@/types";
import type { KeptGraphWrites } from "./snapshotKeptWrites";
import styles from "./ServerRestoredDialog.module.css";

// The pages' names and words are read with the editor's own code, which the first screen doesn't wait for.
const pagesHere = () => import("@/lib/pagesHere");
const SAVED_FILE_KEPT_MS = 60_000;

/**
 * Says so when the server's data was replaced since this device took its
 * copies — a restore, a restore undone, a standby or replica that took over,
 * a server's data brought from another — saying which and when, as the
 * server notes it (lib/dataEpochChange.ts): a person away meanwhile saw only
 * that one of them happened. The copies, and the changes made here the
 * server never got, are from a history the server no longer has, so nothing
 * more is sent; taking the server's anew lets them go, once the person
 * agrees. While it asks, what is typed goes into no page, which it says, and
 * says again at the first key that went nowhere. The pages written in here that
 * the server lacks something of — what it once took and no longer has, too — are
 * named, and their words copied or saved to a file from here at once. "Later" leaves the copies to read, and to copy from. The
 * window that had the server restored takes it anew without asking when
 * this device holds nothing the server never got; with anything unsent, or
 * what is unsent not known, it asks as any other (lib/dataEpoch.ts).
 */
export function ServerRestoredDialog<TResult>({
  mutationOutbox,
  session,
  held = false,
}: {
  mutationOutbox: NativePageMutationBrowser<TResult>;
  session: Session;
  /** Waits behind this device's local lock, still to be answered. */
  held?: boolean;
}) {
  const { t } = useTranslation("syncStatusBadge");
  // Asked of this account's copies alone: a sign-in kept here from an earlier
  // server, refused as the page opened, asks nothing of another (lib/dataEpoch.ts).
  const [open, setOpen] = useState(() => serverWasRestored(session.user.id));
  const [chosenHere, setChosenHere] = useState(() => serverWasRestored(session.user.id) && takeRestoreChosenHere(session.user.id));
  const shown = useAfterTyping(open && !held && !chosenHere);
  const [left, setLeft] = useState<{ pages: PageHere[]; others: number } | null | undefined>(undefined);
  const count = left && left.pages.length + left.others;
  const [given, setGiven] = useState<"copied" | "failed" | "">("");
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const [change, setChange] = useState<DataEpochChange | null>(null);
  const [typed, setTyped] = useState(false);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const { zIndex } = useOverlayLayer(shown, { kind: "alertdialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: () => { if (!busy) putOff(); } });

  useEffect(() => onServerRestored(session.user.id, (epoch) => {
    if (awaitedServerBack(session.user.id, epoch)) return;
    if (takeRestoreChosenHere(session.user.id)) setChosenHere(true);
    setOpen(true);
  }), [session.user.id]);
  // While it is taken anew unasked, the paused notice waits as it does behind the question.
  const answering = shown || (open && chosenHere);
  useEffect(() => {
    setRestoredQuestionShown(answering);
    return () => setRestoredQuestionShown(false);
  }, [answering]);

  // When and why the server's data changed; unread, the question says what may have happened.
  useEffect(() => {
    if (!open || held) return undefined;
    const controller = new AbortController();
    readDataEpochChange(session, controller.signal).then(setChange, () => setChange(null));
    return () => controller.abort();
  }, [open, held, session]);

  // What this device holds that the server never got, counted as sign-out
  // counts it.
  useEffect(() => {
    if (!open || held) return undefined;
    let current = true;
    setLeft(undefined);
    void readChangesLeavingDevice(session, mutationOutbox)
      .then(async ({ pages, others }) => ({ pages: pages.length ? await (await pagesHere()).namePagesHere(session, pages) : [], others }))
      .then((found) => { if (current) setLeft(found); })
      .catch(() => { if (current) setLeft(null); });
    return () => { current = false; };
  }, [mutationOutbox, open, held, session]);

  // Counted, the window that had the server restored takes it anew, or asks —
  // on the restored server opened afresh, in a page opened before it.
  useEffect(() => {
    if (!chosenHere || count === undefined) return;
    if (count === 0) void takeAnew();
    else if (restoredAfterOpening()) void openRestoredAfresh(session);
    else setChosenHere(false);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- takeAnew reads only the session and outbox, as the count does
  }, [chosenHere, count]);

  // What waited behind the question goes on (afterRestoredQuestion).
  function putOff() {
    setOpen(false);
    restoredQuestionPutOff(session.user.id);
  }

  // The named pages' words, whole, as this device last showed them.
  async function giveWords(give: (words: string) => Promise<boolean>) {
    setGiven("");
    try {
      const words = await (await pagesHere()).pagesHereText(session, left?.pages ?? [], t("common:labels.untitled"),
        (pageId) => mutationOutbox.pendingGraphWrites(pageId) as Promise<KeptGraphWrites>);
      setGiven(await give(words) ? "copied" : "failed");
    } catch (error) {
      logProductError("warn", "outbox.persistence", error, { causeStage: "outbox.serverRestored" });
      setGiven("failed");
    }
  }
  const copyWords = () => giveWords(copyText);
  const saveWords = () => giveWords(async (words) => {
    const name = `${t("restored.fileName", { day: new Intl.DateTimeFormat("sv-SE").format(Date.now()) })}.md`;
    const saved = await triggerBrowserFileDownload(new Blob([words], { type: "text/markdown;charset=utf-8" }), name, { revokeAfterMs: SAVED_FILE_KEPT_MS });
    return saved !== "failed";
  }).then(() => setGiven((said) => (said === "copied" ? "" : said)));

  async function takeAnew() {
    setBusy(true);
    setFailed(false);
    try {
      const epoch = restoredServerEpoch(session.user.id) ?? await readServerDataEpoch();
      if (!epoch) throw new Error("The server's data epoch couldn't be read.");
      await takeDataEpochAnew(session.user.id, epoch, async () => {
        await mutationOutbox.discardAll();
        await recordCache.clear(session.user.id);
        await tellFilesNotComing(session).told;
        await forgetDevicePageCopies(session.user.id, true);
      });
      await openRestoredAfresh(session);
    } catch (error) {
      logProductError("warn", "outbox.persistence", error, { causeStage: "outbox.serverRestored" });
      setFailed(true);
      setBusy(false);
      setChosenHere(false);
    }
  }

  if (!shown) return null;
  const dialog = (
    <div ref={overlayRef} className={dialogStyles.overlay} style={{ zIndex }} data-server-restored>
      <div className={dialogStyles.backdrop} />
      <section ref={dialogRef} className={dialogStyles.dialog} role="alertdialog" aria-modal="true" aria-labelledby={titleId}
        aria-busy={busy || undefined} tabIndex={-1} onKeyDown={(event) => {
          // A letter, or a word being composed, typed here goes into no page.
          if (imeComposing(event) || (event.key.length === 1 && event.key !== " " && !event.metaKey && !event.ctrlKey && !event.altKey)) setTyped(true);
        }}>
        <header className={dialogStyles.header}>
          <h2 id={titleId}>{t("restored.title")}</h2>
        </header>
        <div className={dialogStyles.body}>
          <p className={dialogStyles.message} data-server-restored-cause={change?.cause ?? undefined}>
            {change?.changedAt ? t(`restored.cause.${change.cause || "unknown"}`, {
              when: new Intl.DateTimeFormat(activeDateLocale(), { dateStyle: "long", timeStyle: "short" }).format(change.changedAt),
            }) : t("restored.causeUnread")}
          </p>
          <p className={dialogStyles.message}>{t("restored.body")}</p>
          {typed ? <p className={dialogStyles.message} role="alert" data-server-restored-typed>{t("restored.typed")}</p> : null}
          <p className={dialogStyles.message} data-server-restored-count>
            {left === undefined ? t("restored.counting")
              : left === null ? t("restored.countFailed")
                : left.pages.length ? t("restored.pagesHere", { count: left.pages.length })
                  : left.others ? t("restored.unsent", { count: left.others }) : t("restored.nothingUnsent")}
          </p>
          {left?.pages.length ? (
            <div className={styles.pages}>
              <ul className={styles.names} data-server-restored-pages>
                {left.pages.map(({ pageId, title }) => <li key={pageId} className={styles.name}>{title || t("common:labels.untitled")}</li>)}
              </ul>
              <div className={styles.give}>
                <button type="button" className={dialogStyles.secondary} disabled={busy} onClick={() => void copyWords()} data-server-restored-copy>
                  {given === "copied" ? t("restored.copied") : t("restored.copyAll")}
                </button>
                <button type="button" className={dialogStyles.secondary} disabled={busy} onClick={() => void saveWords()} data-server-restored-save>
                  {t("restored.saveFile")}
                </button>
              </div>
              {given === "failed" ? <p className={dialogStyles.message} role="alert">{t("restored.giveFailed")}</p> : null}
              {left.others ? <p className={dialogStyles.message}>{t("restored.othersToo", { count: left.others })}</p> : null}
            </div>
          ) : null}
          {failed ? <p className={dialogStyles.message} role="alert">{t("restored.failed")}</p> : null}
          <div className={dialogStyles.actions}>
            <button type="button" className={dialogStyles.secondary} disabled={busy} onClick={putOff}>
              {t("restored.later")}
            </button>
            <button type="button" className={dialogStyles.primary} disabled={busy} onClick={() => void takeAnew()}
              data-server-restored-take>
              {busy ? t("restored.taking") : t("restored.take")}
            </button>
          </div>
        </div>
      </section>
    </div>
  );
  return typeof document === "undefined" ? dialog : createPortal(dialog, document.body);
}
