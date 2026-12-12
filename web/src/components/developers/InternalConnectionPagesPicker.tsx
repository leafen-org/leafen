import { useId, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { PageIconGlyph } from "@/components/page/PageIcon";
import { PendingCheckbox } from "@/components/PendingCheckbox";
import { useProductPages } from "@/components/product/productPagesContext";
import { Search } from "@/icons/leafen";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { outOfTrashIn } from "@/lib/pageIndex";
import { usePageNames } from "@/lib/pageNames";
import { useRowsShownAsReached } from "@/lib/rowsShownAsReached";
import { PageTitleText } from "@/components/page/TitleWithCustomEmoji";
import { publicMutationService } from "@/lib/publicMutationService";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import styles from "@/components/settings/DeveloperSettings.module.css";
import own from "./InternalConnection.module.css";

/**
 * The workspace's pages, found by name, each one chosen or not at once — a
 * connection's grant (page_notion_connections.go) or another choice
 * (toggle): a guest invite link's pages (TopBarShareGuestLinks). A
 * connection's "편집 권한" chooses in ConnectionPagesAccessDialog.
 */
export function InternalConnectionPagesPicker({ session, grantId, toggle: change, chosen, onChanged, onClose, title, workspaceId, failedText }: {
  session: Session; grantId?: string; toggle?(pageId: string, connect: boolean): Promise<void>;
  /** Its heading where it chooses pages for something else (a guest invite link, TopBarShareGuestLinks). */
  title?: string;
  /** The one workspace its pages come from (an MCP token's, a guest invite link's); none, every one listed. */
  workspaceId?: string;
  /** What a change it can't make says when the server gives no reason. */
  failedText?: string;
  chosen: ReadonlySet<string>; onChanged(): void; onClose(): void;
}) {
  const pageNames = usePageNames();
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const titleId = useId();
  const dialogRef = useRef<HTMLElement>(null), searchRef = useRef<HTMLInputElement>(null);
  const pages = useProductPages();
  const [query, setQuery] = useState("");
  const [on, setOn] = useState(() => new Set(chosen));
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const { zIndex } = useOverlayLayer(true, { kind: "dialog", ref: dialogRef, onEscape: onClose, initialFocus: searchRef });
  const needle = query.trim().toLocaleLowerCase();
  const found = useMemo(() => {
    const listed = pages?.pages ?? [], outOfTrash = outOfTrashIn(listed);
    return listed.filter((page) => outOfTrash(page) && (!workspaceId || page.workspaceId === workspaceId) &&
      (!needle || pageNames.title(page).toLocaleLowerCase().includes(needle)));
  }, [pages?.pages, needle, pageNames, workspaceId]);
  // Every page found, drawn as the list scrolls to them.
  const { rows: candidates, end } = useRowsShownAsReached(found, needle);
  async function toggle(pageId: string) {
    if (busy) return;
    setBusy(pageId);
    setError("");
    try {
      const connect = !on.has(pageId);
      if (change) await change(pageId, connect);
      else {
        const state = await publicMutationService.appConnections(session, pageId, new AbortController().signal);
        await publicMutationService.changeAppConnection(session, pageId, { expectedRevision: state.revision, action: connect ? "connect" : "disconnect", grantId: grantId ?? "" });
      }
      setOn((current) => { const next = new Set(current); if (connect) next.add(pageId); else next.delete(pageId); return next; });
      onChanged();
    } catch (failure) {
      setError(settingsErrorMessage(failure, failedText ?? t("appFailed")));
    } finally {
      setBusy("");
    }
  }
  return createPortal(
    <div className={styles.overlay} style={{ zIndex }} data-internal-connection-pages>
      <Backdrop className={styles.backdrop} onClick={onClose} />
      <section ref={dialogRef} className={styles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId}>
        <h2 id={titleId} className={styles.dialogTitle}>{title ?? t("developerTools.internal.editAccess")}</h2>
        <div className={styles.dialogBody}>
          <label className={own.search}>
            <Search size="small" aria-hidden="true" />
            <input ref={searchRef} value={query} placeholder={t("developerTools.internal.accessSearch")} aria-label={t("developerTools.internal.accessSearch")}
              onChange={(event) => setQuery(event.currentTarget.value)} />
          </label>
          <div className={own.pickList}>
            {candidates.map((page) => (
              <label key={page.id} className={own.pageRow} data-connection-pick={page.id}>
                <PendingCheckbox checked={on.has(page.id)} busy={busy === page.id} onChange={() => void toggle(page.id)} />
                <PageIconGlyph page={page} size={18} emojiBox={20} />
                <span><PageTitleText page={page} /></span>
              </label>
            ))}
            {end ? <div ref={end} aria-hidden="true" /> : null}
          </div>
          {error ? <p className={styles.error} role="alert">{error}</p> : null}
          <div className={styles.dialogActions}>
            <button type="button" className={styles.primary} onClick={onClose}>{t("common:actions.done")}</button>
          </div>
        </div>
      </section>
    </div>,
    document.body,
  );
}
