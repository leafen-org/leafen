import { useState } from "react";
import { useTranslation } from "react-i18next";
import { RestoreIcon, Trash } from "@/icons/leafen";
import { confirmAction } from "../ConfirmActionDialog";
import { HoverTip } from "../IconTipButton";
import { actorLabel, personName } from "@/lib/peopleDirectory";
import { restoreClosedWords } from "@/lib/pageTrash";
import { sentenceWithTime } from "@/lib/relativeTime";
import { useTrashLegalHoldAnswer } from "@/lib/trashLegalHolds";
import type { Page, Session } from "@/types";
import styles from "../page/PageArchiveBanner.module.css";
import { joinSentences } from "@/lib/sentenceGap";

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

/**
 * How long ago the page went to the trash, at the head of the banner's own
 * sentence: "방금", "5분 전에", "3시간 전에", "2일 전에".
 */
function movedWhen(trashedAt: string): { key: string; count?: number } {
  const elapsed = Date.now() - new Date(trashedAt).getTime();
  if (!Number.isFinite(elapsed) || elapsed < MINUTE) return { key: "rowBanner.when.justNow" };
  if (elapsed < HOUR) return { key: "rowBanner.when.minutes", count: Math.floor(elapsed / MINUTE) };
  if (elapsed < DAY) return { key: "rowBanner.when.hours", count: Math.floor(elapsed / HOUR) };
  return { key: "rowBanner.when.days", count: Math.floor(elapsed / DAY) };
}

/**
 * Who sent something to the trash, by name, as its banner and its mention's
 * tip name them (TrashedMentionTip.tsx): the people directory's name, the
 * reader's own while it is them, else the directory's word for them.
 */
export function trashMoverName(trashedBy: string, currentUserId?: string, currentUserName?: string) {
  const mine = !trashedBy || trashedBy === currentUserId;
  return personName(trashedBy) || (mine ? currentUserName?.trim() : "") || actorLabel(trashedBy, currentUserId);
}

// A page stays in the trash 30 days (the workspace's fixed keeping); the
// banner says how many are left (its language file).
const TRASH_KEPT_DAYS = 30;
function daysLeft(trashedAt: string) {
  const left = new Date(trashedAt).getTime() + TRASH_KEPT_DAYS * DAY - Date.now();
  return Number.isFinite(left) ? Math.max(1, Math.ceil(left / DAY)) : TRASH_KEPT_DAYS;
}

/**
 * Whether the reader may delete a database page in the trash forever
 * (`deleteClosed`, the server's word, as a page's band reads it), whether an
 * active legal hold keeps it (lib/trashLegalHolds.ts), and whether they may
 * bring it back — its page's access, edit or more, and its database's
 * (`restoreClosed`, the server's word: an item shared to edit on its own in
 * a database they read only comes back by its toast alone) — for its
 * band to say each before the press.
 */
export function useRowTrashDeletion(session: Session | undefined, { workspaceId, row, accessRole, restoreClosed, deleteClosed }: {
  workspaceId: string;
  row: { id: string; trashedAt: string };
  accessRole?: "view" | "comment" | "edit" | "full_access";
  restoreClosed?: boolean;
  deleteClosed?: Page["deleteClosed"];
}) {
  const canDeleteForever = !deleteClosed;
  const held = useTrashLegalHoldAnswer(session, workspaceId, Boolean(row.trashedAt), row.trashedAt, { pageIds: [row.id] });
  const closed: Page["restoreClosedBy"] = accessRole === "view" || accessRole === "comment" || restoreClosed ? "access" : undefined;
  return { canDeleteForever, restoreClosed: closed, ...trashHoldShown(held, row.id, canDeleteForever) };
}

/**
 * What a trashed band says of a legal hold on the item (its key among the
 * held), as the answer to it stands: whether the hold keeps it, and whether
 * that is known yet. Only those who may delete it forever wait for it: the
 * server tells the workspace's owners (and the organization's legal hold
 * managers) and answers others none, and a dim button stays dim either way.
 */
export function trashHoldShown(held: ReadonlySet<string> | undefined, key: string, canDeleteForever: boolean) {
  return { keptByHold: held?.has(key) ?? false, holdKnown: held !== undefined || !canDeleteForever };
}

/**
 * The banner on a page in the trash: white on red, who moved the page to the
 * trash and how long ago, "페이지 복원", and for whoever may, "영구 삭제하기"
 * that asks once more in a confirmation card, as its trash list does. The
 * mover is named even when it is the reader.
 */
export function DatabaseRowTrashBanner({
  trashedAt,
  trashedBy,
  currentUserId,
  currentUserName,
  onRestore,
  onDeleteForever,
  restoreClosed,
  canDeleteForever = true,
  keptByHold = false,
  holdKnown = true,
}: {
  trashedAt: string;
  trashedBy: string;
  currentUserId?: string;
  currentUserName?: string;
  onRestore?: () => Promise<boolean>;
  onDeleteForever?: () => Promise<boolean>;
  /**
   * What keeps the reader from bringing it back (edit access to it, and to
   * its database for an item, or to the teamspace it goes back to the top
   * of, as the trash offers it): they see the button dim and, on it, why,
   * rather than a refusal after the press.
   */
  restoreClosed?: Page["restoreClosedBy"];
  /**
   * Whether the reader may delete it forever (the server keeps that to the
   * workspace's owner and, in one's own private pages, to them): someone
   * else sees the button dim and, on it, why; the trash window's lines say
   * the same.
   */
  canDeleteForever?: boolean;
  /**
   * An active legal hold keeps it from deletion for good: in place of the 30
   * days the banner says so, and its "영구 삭제하기" is dim with why on it,
   * as before the press rather than the refusal after it.
   */
  keptByHold?: boolean;
  /**
   * Whether that is known yet (trashHoldShown): until it is, the band keeps
   * its place with nothing in it to read or press, and then shows its words
   * and buttons where they stay — drawn first without the hold and redrawn
   * with it, the longer words moved "페이지 복원" under a press meant for
   * "영구 삭제하기".
   */
  holdKnown?: boolean;
}) {
  const { t } = useTranslation("trashView");
  const [busy, setBusy] = useState(false);
  // "페이지 복원" takes the banner away at the press; one the server refuses
  // brings it back (a press answers on the next frame). Deleting for good is
  // the server's to decide: the banner stays,
  // its buttons pressed, until it answers.
  const [leftAt, setLeftAt] = useState("");
  if (!trashedAt || leftAt === trashedAt) return null;
  const restore = (action: () => Promise<boolean>) => {
    setLeftAt(trashedAt);
    void action().then((done) => { if (!done) setLeftAt(""); }, () => setLeftAt(""));
  };
  const deleteForever = async (action: () => Promise<boolean>) => {
    if (!await confirmAction({
      message: t("confirm.deletePage"), detail: t("confirm.deletePageDetail"), confirmLabel: t("rowBanner.deleteForever"), danger: true,
    })) return;
    setBusy(true);
    void action().finally(() => setBusy(false));
  };
  const actor = trashMoverName(trashedBy, currentUserId, currentUserName);
  const moved = movedWhen(trashedAt);
  // The hold first: it keeps the page from everyone, its owners too (a compliance admin is told of it).
  const refused = keptByHold ? t("confirm.legalHoldError") : t("deleteForeverNotAllowed");
  const when = moved.count === undefined ? t(moved.key) : t(moved.key, { count: moved.count });
  return (
    <div className={`${styles.banner} ${styles.trash}`} role="status" data-row-trash-banner
      data-hold-pending={holdKnown ? undefined : ""} aria-busy={holdKnown ? undefined : true}>
      <span className={styles.message}>
        {joinSentences([sentenceWithTime((time) => t("rowBanner.movedToTrash", { actor, when: time }), when),
          keptByHold ? t("rowBanner.keptByHold") : t("rowBanner.deletedIn", { count: daysLeft(trashedAt) })])}
      </span>
      {/* Its buttons go as one group: a wider touch screen wraps them under the words together. */}
      <span className={styles.actions}>
        {onRestore && !restoreClosed ? (
          <button type="button" className={styles.action} data-row-restore disabled={busy}
            aria-busy={busy || undefined} onClick={() => restore(onRestore)}>
            <RestoreIcon size="tiny" aria-hidden="true" />
            {t("rowBanner.restore")}
          </button>
        ) : onRestore && restoreClosed ? (
          <HoverTip label={t(restoreClosedWords(restoreClosed))} wide>
            <button type="button" className={styles.action} data-row-restore aria-disabled="true"
              aria-description={t(restoreClosedWords(restoreClosed))}>
              <RestoreIcon size="tiny" aria-hidden="true" />
              {t("rowBanner.restore")}
            </button>
          </HoverTip>
        ) : null}
        {onDeleteForever && canDeleteForever && !keptByHold ? (
          <button type="button" className={styles.action} data-row-delete-forever disabled={busy}
            aria-busy={busy || undefined} onClick={() => void deleteForever(onDeleteForever)}>
            <Trash size="tiny" aria-hidden="true" />
            {t("rowBanner.deleteForever")}
          </button>
        ) : onDeleteForever ? (
          <HoverTip label={refused} wide>
            <button type="button" className={styles.action} data-row-delete-forever aria-disabled="true"
              aria-description={refused} data-kept-by-hold={keptByHold ? "" : undefined}>
              <Trash size="tiny" aria-hidden="true" />
              {t("rowBanner.deleteForever")}
            </button>
          </HoverTip>
        ) : null}
      </span>
    </div>
  );
}
