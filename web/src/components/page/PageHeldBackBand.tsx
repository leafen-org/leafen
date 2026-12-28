import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { LockIcon } from "@/icons/leafen";
import { HELD_MOVES_PART, openServerAdmin, serverAdminHref } from "@/components/serverAdmin/serverAdminModel";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { displayDateTime } from "@/lib/displayDate";
import { heldBackReason, pageBusyDatabaseMovingBack, usePageBusy } from "@/lib/pageBusy";
import { useServerAdministrator } from "@/lib/serverAdministrator";
import type { Session } from "@/types";
import { listUndoHolds, type UndoHold } from "@/undoHoldApi";
import styles from "./PageSplitBand.module.css";

/**
 * A page a move stuck on its way back holds: open to read and closed to
 * changes until it is back, which may take a day and more
 * (internal/app/undo_hold_reading.go). Its band says so for as long, to
 * whoever reads it: why, that nothing is lost and why changes wait, that the
 * server goes on trying and the page is theirs to edit again by itself, and
 * who can free it sooner, where. A server administrator has the way there,
 * once the move is one they may choose about — stuck for about a day. `said`
 * is what a database item's own read says of it, where nothing else asks.
 * Where only a database of the page is on its way back, the page is edited as
 * ever and the band says that the database alone waits. On
 * a phone's width it says what is so and why, the rest a press away.
 */
export function PageHeldBackBand({ session, pageId, said }: { session: Session; pageId: string; said?: string }) {
  const { t } = useTranslation(["topBar"]);
  const reason = heldBackReason(usePageBusy(pageId)) ?? heldBackReason(said);
  const administrator = useServerAdministrator(session, Boolean(reason));
  const [hold, setHold] = useState<UndoHold | null>(null);
  // On a phone's width the page would be under it whole: the rest opens at a press.
  const { mobile } = useSidebarLayout(true);
  const [open, setOpen] = useState(false);
  useEffect(() => {
    if (!reason || !administrator) return undefined;
    const controller = new AbortController();
    // Unread, the band says where to choose, without the way there.
    void listUndoHolds(session, controller.signal).then(({ items }) => {
      const mine = items.find(({ kind, page, split }) => page.id === pageId || kind === "block-move" && (split.back.id === pageId || split.away.id === pageId))
        ?? (reason === "workspaceMovingBack" ? items.find(({ kind }) => kind === "page-workspace-move") : undefined);
      setHold(mine ?? null);
    }, () => undefined);
    return () => { controller.abort(); setHold(null); };
  }, [administrator, pageId, reason, session]);
  if (!reason) return null;
  // The page's words, or its database's alone.
  const only = reason === pageBusyDatabaseMovingBack ? "database" : "page";
  const place = hold ? { section: "server-data", part: HELD_MOVES_PART } : null;
  return (
    <div className={styles.band} role="status" data-page-held-back-band={reason}>
      <LockIcon size="small" className={styles.icon} aria-hidden="true" />
      <span className={styles.text}>
        <strong className={styles.head}>{t(only === "database" ? "heldBackBand.databaseTitle" : "heldBackBand.title")}</strong>
        <span className={styles.line}>{t(`heldBackBand.why.${reason}`)}</span>
        {mobile ? (
          <button type="button" className={styles.more} aria-expanded={open} onClick={() => setOpen((current) => !current)} data-page-held-back-more>
            {t(open ? "heldBackBand.less" : "heldBackBand.more")}
          </button>
        ) : null}
        {mobile && !open ? null : (
          <>
            <span className={styles.line}>{t(only === "database" ? "heldBackBand.databaseSafe" : "heldBackBand.safe")}</span>
            <span className={styles.line}>
              {t("heldBackBand.byItself")}{" "}
              {place && hold ? t("heldBackBand.administratorNow", { since: displayDateTime(hold.heldSince) }) : t("heldBackBand.administrator")}
            </span>
          </>
        )}
        {place ? (
          <a className={styles.go} href={serverAdminHref(place)} data-page-held-back-choose
            onClick={(event) => { if (event.metaKey || event.ctrlKey || event.shiftKey) return; event.preventDefault(); openServerAdmin(place); }}>
            {t("heldBackBand.choose")}
          </a>
        ) : null}
      </span>
    </div>
  );
}
