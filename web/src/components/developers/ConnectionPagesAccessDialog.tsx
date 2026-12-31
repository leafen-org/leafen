import { useId, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { HoverTip } from "@/components/IconTipButton";
import { PageIconGlyph, WorkspaceIconGlyph } from "@/components/page/PageIcon";
import { PageTitleText } from "@/components/page/TitleWithCustomEmoji";
import { useProductPages } from "@/components/product/productPagesContext";
import { childTreePages, privateRootsOf, rootTreePages, sharedSectionPages } from "@/components/sidebar/pageTreeModel";
import { ChevronLeft, ChevronRight, FileText, InfoIcon, Search } from "@/icons/leafen";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { outOfTrashIn } from "@/lib/pageIndex";
import { usePageNames } from "@/lib/pageNames";
import { useRowsShownAsReached } from "@/lib/rowsShownAsReached";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import { nameInitial } from "@/lib/nameInitial";
import { useKeptTeamspaces } from "@/lib/workspaceTeamspaces";
import type { Page, Session } from "@/types";
import dialogStyles from "@/components/settings/DeveloperSettings.module.css";
import styles from "./ConnectionPagesAccessDialog.module.css";

/** Where the list stands: the groups, a group's pages, a teamspace's, or the pages under a page. */
type Level = { kind: "groups" } | { kind: "teamspaces" } | { kind: "teamspace"; id: string; name: string }
  | { kind: "shared" } | { kind: "private" } | { kind: "page"; page: Page };

/**
 * "편집 권한"'s window. What is chosen changes only on
 * "저장하기": each page chosen or let go is applied then, in order; closed or
 * cancelled, nothing changes. Choosing a page reaches the pages under it too.
 * An API token connection's page and an MCP token's page choose through it.
 */
export function ConnectionPagesAccessDialog({ session, workspaceId, chosen, apply, applyAll, onChanged, onClose, failedText }: {
  session: Session; workspaceId: string; chosen: ReadonlySet<string>;
  /** Adds the page (connect) or lets it go, one page at a time (an API token connection's). */
  apply?(pageId: string, connect: boolean): Promise<void>;
  /** Or keeps the pages chosen at once (an MCP token's). */
  applyAll?(pageIds: string[]): Promise<void>;
  onChanged(): void; onClose(): void;
  /** What a change it can't make says when the server gives no reason. */
  failedText?: string;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const pageNames = usePageNames();
  const titleId = useId();
  // A page's own "연결" menu adds an API token connection; what is kept to pages at once is in no page's menu.
  const help = t(applyAll ? "developerTools.internal.accessHelpChosen" : "developerTools.internal.accessHelp");
  const overlayRef = useRef<HTMLDivElement>(null), dialogRef = useRef<HTMLElement>(null), searchRef = useRef<HTMLInputElement>(null);
  const product = useProductPages();
  const kept = useKeptTeamspaces(session.user.id, workspaceId);
  const [query, setQuery] = useState("");
  const [levels, setLevels] = useState<Level[]>([{ kind: "groups" }]);
  const [on, setOn] = useState(() => new Set(chosen));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: () => { if (!busy) onClose(); }, initialFocus: searchRef,
  });
  const pages = useMemo(() => {
    const listed = product?.pages ?? [], outOfTrash = outOfTrashIn(listed);
    return listed.filter((page) => page.workspaceId === workspaceId && outOfTrash(page));
  }, [product?.pages, workspaceId]);
  const shared = useMemo(() => new Set(product?.sharedPageIds ?? []), [product?.sharedPageIds]);
  const level = levels[levels.length - 1];
  const needle = query.trim().toLocaleLowerCase();
  const found = useMemo(() => needle
    ? pages.filter((page) => pageNames.title(page).toLocaleLowerCase().includes(needle)) : [],
  [needle, pages, pageNames]);
  const roots = useMemo(() => rootTreePages(pages), [pages]);
  const all: readonly Page[] = needle ? found
    : level.kind === "teamspace" ? roots.filter((page) => page.teamspaceId === level.id)
    : level.kind === "shared" ? sharedSectionPages(pages, shared, product?.workspaceWidePageIds)
    : level.kind === "private" ? privateRootsOf(roots, shared)
    : level.kind === "page" ? childTreePages(pages, level.page.id) : [];
  // Every page found or in the group, drawn as the box scrolls to them.
  const { rows: listed, end } = useRowsShownAsReached(all, needle ? `search:${needle}` : level);
  const teamspaces = (kept?.teamspaces ?? []).filter((teamspace) => roots.some((page) => page.teamspaceId === teamspace.id));
  const open = (next: Level) => setLevels([...levels, next]);
  const groupName = (one: Level) => one.kind === "teamspaces" ? t("developerTools.internal.accessDialog.teamspaces")
    : one.kind === "teamspace" ? one.name : one.kind === "shared" ? t("developerTools.internal.accessDialog.shared")
    : one.kind === "private" ? t("developerTools.internal.accessDialog.private") : one.kind === "page" ? pageNames.title(one.page) : "";
  const toggle = (pageId: string) => setOn((current) => {
    const next = new Set(current);
    if (next.has(pageId)) next.delete(pageId); else next.add(pageId);
    return next;
  });
  // Applies what changed, in order; a refusal says why and leaves the window open on what is left.
  async function save() {
    if (busy) return;
    const changes = [...[...on].filter((id) => !chosen.has(id)).map((id) => [id, true] as const),
      ...[...chosen].filter((id) => !on.has(id)).map((id) => [id, false] as const)];
    if (!changes.length) return onClose();
    setBusy(true);
    setError("");
    let applied = 0;
    try {
      if (applyAll) {
        await applyAll([...on]);
        applied++;
      } else for (const [pageId, connect] of changes) {
        await apply?.(pageId, connect);
        applied++;
      }
      onChanged();
      onClose();
    } catch (failure) {
      if (applied) onChanged();
      setError(settingsErrorMessage(failure, failedText ?? t("appFailed")));
    } finally {
      setBusy(false);
    }
  }
  const groupRow = (key: string, label: React.ReactNode, next: Level, icon?: React.ReactNode) => (
    <button key={key} type="button" className={styles.groupRow} data-access-group={key} onClick={() => open(next)}>
      {icon}<span className={styles.rowLabel}>{label}</span><ChevronRight size="small" aria-hidden="true" />
    </button>
  );
  return createPortal(
    <div ref={overlayRef} className={dialogStyles.overlay} style={{ zIndex }} data-connection-pages-access>
      <Backdrop className={dialogStyles.backdrop} disabled={busy} onClick={onClose} />
      <section ref={dialogRef} className={`${dialogStyles.dialog} ${styles.dialog}`} role="dialog" aria-modal="true" aria-labelledby={titleId}
        aria-busy={busy || undefined}>
        <div className={styles.head}>
          <FileText size="card" aria-hidden="true" className={styles.mark} />
          <h2 id={titleId} className={styles.title}>{t("developerTools.internal.accessDialog.title")}</h2>
          <p className={styles.description}>{t("developerTools.internal.accessDialog.description")}</p>
        </div>
        <span className={styles.pickLabel}>{t("developerTools.internal.accessDialog.pick")}
          <HoverTip label={help} placement="top" className={styles.help}><InfoIcon size="small" aria-label={help} /></HoverTip></span>
        <label className={styles.search}>
          <Search size="small" aria-hidden="true" />
          <input ref={searchRef} value={query} placeholder={t("developerTools.internal.accessDialog.search")}
            aria-label={t("developerTools.internal.accessDialog.search")} onChange={(event) => setQuery(event.currentTarget.value)} />
        </label>
        <div className={styles.box} data-connection-access-tree>
          {!needle && level.kind !== "groups" ? (
            <button type="button" className={styles.backRow} data-access-back onClick={() => setLevels(levels.slice(0, -1))}>
              <ChevronLeft size="small" aria-hidden="true" /><span className={styles.rowLabel}>{groupName(level)}</span>
            </button>
          ) : null}
          {!needle && level.kind === "groups" ? <>
            {groupRow("teamspaces", t("developerTools.internal.accessDialog.teamspaces"), { kind: "teamspaces" })}
            {groupRow("shared", t("developerTools.internal.accessDialog.shared"), { kind: "shared" })}
            {groupRow("private", t("developerTools.internal.accessDialog.private"), { kind: "private" })}
          </> : !needle && level.kind === "teamspaces" ? teamspaces.map((teamspace) => groupRow(teamspace.id, teamspace.name,
            { kind: "teamspace", id: teamspace.id, name: teamspace.name },
            <WorkspaceIconGlyph icon={teamspace.icon} size={14} emojiBox={18} fallback={nameInitial(teamspace.name)} />))
            : listed.map((page) => {
              const under = !needle && childTreePages(pages, page.id).length > 0;
              return (
                <div key={page.id} className={styles.pageRow} data-connection-pick={page.id}>
                  <label className={styles.pageChoice}>
                    <input type="checkbox" checked={on.has(page.id)} disabled={busy} onChange={() => toggle(page.id)} />
                    <PageIconGlyph page={page} size={18} emojiBox={20} />
                    <span className={styles.rowLabel}><PageTitleText page={page} /></span>
                  </label>
                  {under ? <button type="button" className={styles.into} aria-label={pageNames.title(page)}
                    onClick={() => open({ kind: "page", page })}><ChevronRight size="small" aria-hidden="true" /></button> : null}
                </div>
              );
            })}
          {end ? <div ref={end} aria-hidden="true" /> : null}
          {/* Opened where no page list is, it is being read (AgentReachPages). */}
          {!product && (needle || level.kind !== "groups") ? <p className={styles.empty} role="status">{t("developerTools.internal.accessDialog.reading")}</p>
            : (needle || level.kind !== "groups") && !(level.kind === "teamspaces" && !needle ? teamspaces.length : listed.length)
            ? <p className={styles.empty}>{t("developerTools.internal.accessDialog.empty")}</p> : null}
        </div>
        {error ? <div className={dialogStyles.error} role="alert">{error}</div> : null}
        <div className={styles.actions}>
          <button type="button" className={styles.cancel} disabled={busy} onClick={onClose}>{t("developerTools.internal.accessDialog.cancel")}</button>
          <button type="button" className={dialogStyles.primary} disabled={busy} data-connection-access-save
            onClick={() => void save()}>{t("developerTools.internal.accessDialog.save")}</button>
        </div>
      </section>
    </div>,
    document.body,
  );
}
