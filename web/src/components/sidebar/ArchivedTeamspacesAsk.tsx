import { useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { teamspaceGlyph } from "@/components/teamspace/KeptIconGlyph";
import { ArchiveIcon } from "@/icons/leafen";
import { newId } from "@/lib/ids";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { useProductToast } from "@/lib/productToast";
import { requestTeamspacesRead, useKeptTeamspaces } from "@/lib/workspaceTeamspaces";
import { createTeamspaceApi } from "@/teamspaceApi";
import type { TeamspaceArchivedAsk, TeamspaceMutationAction } from "@/teamspaceWire.generated";
import type { Session, Workspace } from "@/types";
import card from "./SidebarCardSlot.module.css";
import styles from "./ArchivedTeamspacesAsk.module.css";

/**
 * What an update leaves to a teamspace's owner and the workspace's: a
 * teamspace archived now stays open to the workspace it was open to, and
 * those archived before were shut to it. They stay shut until someone says
 * here, of each, whether it opens again. The card stands over the sidebar's
 * foot, a phone's tabs too, beside no other's turn, until all are answered.
 */
export function ArchivedTeamspacesAsk({ session, workspace }: { session: Session; workspace: Workspace | null }) {
  const { t } = useTranslation("teamspaceDialog");
  const [open, setOpen] = useState(false);
  const asks = useKeptTeamspaces(session.user.id, workspace?.id ?? "")?.archivedAsks ?? [];
  if (!workspace || !asks.length) return null;
  return (<>
    <div className={card.area} data-archived-teamspaces-ask>
      <div className={card.card}>
        <button type="button" className={card.open} onClick={() => setOpen(true)}>
          <span className={card.icon}><ArchiveIcon size="regular" aria-hidden="true" /></span>
          <span className={card.text}>
            <span className={card.title}>{t("archivedAsk.card", { count: asks.length })}</span>
            <span className={card.body}>{t("archivedAsk.cardBody")}</span>
          </span>
        </button>
      </div>
    </div>
    {open ? <AskWindow asks={asks} session={session} workspaceId={workspace.id} onClose={() => setOpen(false)} /> : null}
  </>);
}

function AskWindow({ asks, session, workspaceId, onClose }: {
  asks: readonly TeamspaceArchivedAsk[]; session: Session; workspaceId: string; onClose(): void;
}) {
  const { t } = useTranslation(["teamspaceDialog", "common"]);
  const { notify } = useProductToast();
  const dialogRef = useRef<HTMLDivElement>(null);
  const laterRef = useRef<HTMLButtonElement>(null);
  const titleId = useId();
  const [busy, setBusy] = useState(false);
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [dialogRef.current?.parentElement], onEscape: () => { if (!busy) onClose(); },
    initialFocus: laterRef,
  });

  async function answer(some: readonly TeamspaceArchivedAsk[], action: TeamspaceMutationAction) {
    if (busy) return;
    setBusy(true);
    try {
      for (const one of some) {
        await createTeamspaceApi().mutateTeamspace(session, workspaceId, {
          action, teamspaceId: one.id, expectedRevision: one.revision, requestId: newId(),
        });
      }
      notify(some.length > 1 ? t("archivedAsk.keptAllShut", { count: some.length })
        : t(action === "open_archived" ? "archivedAsk.opened" : "archivedAsk.keptShut", { name: some[0].name }), "success");
      if (some.length === asks.length) onClose();
    } catch {
      notify(t("error.action"), "error");
    } finally {
      requestTeamspacesRead(workspaceId);
      setBusy(false);
    }
  }

  return createPortal(
    <div className={styles.overlay} style={{ zIndex }}>
      <Backdrop className={styles.backdrop} onClick={() => { if (!busy) onClose(); }} />
      <div ref={dialogRef} className={styles.window} role="dialog" aria-modal="true" aria-labelledby={titleId} data-archived-teamspaces-window>
        <h2 id={titleId}>{t("archivedAsk.title")}</h2>
        <p>{t("archivedAsk.body")}</p>
        <ul className={styles.list}>
          {asks.map((one) => (
            <li key={one.id} className={styles.row} data-archived-ask={one.id}>
              <span className={styles.glyph} aria-hidden="true">{teamspaceGlyph(one)}</span>
              <span className={styles.words}>
                <span className={styles.name}>{one.name}</span>
                <span className={styles.gives}>{t(`archivedAsk.gives.${one.pageRole}`)}</span>
              </span>
              <span className={styles.answers}>
                <button type="button" className={styles.shut} disabled={busy} aria-label={t("archivedAsk.keepShutNamed", { name: one.name })}
                  onClick={() => void answer([one], "keep_archived_shut")}>{t("archivedAsk.keepShut")}</button>
                <button type="button" className={styles.reopen} disabled={busy} aria-label={t("archivedAsk.openNamed", { name: one.name })}
                  onClick={() => void answer([one], "open_archived")}>{t("archivedAsk.open")}</button>
              </span>
            </li>
          ))}
        </ul>
        <div className={styles.foot}>
          {asks.length > 1 ? <button type="button" className={styles.shut} disabled={busy}
            onClick={() => void answer(asks, "keep_archived_shut")}>{t("archivedAsk.keepAllShut")}</button> : null}
          <button ref={laterRef} type="button" className={styles.shut} disabled={busy} onClick={onClose}>{t("archivedAsk.later")}</button>
        </div>
      </div>
    </div>,
    document.body,
  );
}
