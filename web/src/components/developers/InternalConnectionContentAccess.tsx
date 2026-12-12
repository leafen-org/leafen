import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { HoverTip } from "@/components/IconTipButton";
import { listedPageIcon, PageIconGlyph } from "@/components/page/PageIcon";
import { useProductPages } from "@/components/product/productPagesContext";
import { ReadFailed } from "@/components/ReadFailed";
import { ChevronDown, ChevronRight, InfoIcon, Search } from "@/icons/leafen";
import { listInternalConnectionPages, type InternalConnection, type InternalConnectionPage as ConnectionPage } from "@/lib/internalConnections";
import { pagesByIdOf } from "@/lib/pageIndex";
import { listedPageNameKind, untitledPageDisplayTitle } from "@/lib/pageTitle";
import { publicMutationService } from "@/lib/publicMutationService";
import type { Session } from "@/types";
import { ConnectionPagesAccessDialog } from "./ConnectionPagesAccessDialog";
import styles from "./DeveloperTools.module.css";
import own from "./InternalConnection.module.css";

/**
 * "콘텐츠 사용 권한": its title, the
 * line under it with its ⓘ at the line's end, "편집 권한" at the card's end,
 * the search, and the pages the connection reaches under the dim "공유된
 * 페이지 (N개 페이지)", opened. "편집 권한" opens "페이지 사용
 * 권한 관리" (ConnectionPagesAccessDialog), where each page chosen or let go
 * is added or taken off as its page menu's "연결" does
 * (page_notion_connections.go), on "저장하기".
 */
export function InternalConnectionContentAccess({ session, workspaceId, connection, onPages }: {
  session: Session; workspaceId: string; connection: InternalConnection; onPages(count: number): void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const pagesById = pagesByIdOf(useProductPages()?.pages ?? []);
  const [items, setItems] = useState<ConnectionPage[] | null>(null);
  const [query, setQuery] = useState("");
  const [open, setOpen] = useState(false);
  const [editing, setEditing] = useState(false);
  const [generation, setGeneration] = useState(0);
  // A read that failed says so where the pages show, with a way to read again — not "0 pages".
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    const controller = new AbortController();
    setFailed(false);
    void listInternalConnectionPages(session, workspaceId, connection.id, controller.signal)
      .then((listed) => { setItems(listed); onPages(listed.length); })
      .catch(() => { if (!controller.signal.aborted) setFailed(true); });
    return () => controller.abort();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [connection.id, generation, session, workspaceId]);
  const needle = query.trim().toLocaleLowerCase();
  const shown = (items ?? []).filter((page) => !needle || page.title.toLocaleLowerCase().includes(needle));
  async function apply(pageId: string, connect: boolean) {
    const state = await publicMutationService.appConnections(session, pageId, new AbortController().signal);
    await publicMutationService.changeAppConnection(session, pageId, {
      expectedRevision: state.revision, action: connect ? "connect" : "disconnect", grantId: connection.grantId,
    });
  }
  return (
    <section className={styles.card} data-connection-card="access">
      <div className={own.cardHead}>
        <div>
          <h2 className={styles.cardTitle}>{t("developerTools.internal.access")}</h2>
          <p className={`${styles.description} ${own.description}`}>{t("developerTools.internal.accessDescription")}
            <HoverTip label={t("developerTools.internal.accessHelp")} placement="top" className={own.help}>
              <InfoIcon size="small" aria-label={t("developerTools.internal.accessHelp")} /></HoverTip></p>
        </div>
        <button type="button" className={own.link} data-connection-access-edit onClick={() => setEditing(true)}>{t("developerTools.internal.editAccess")}</button>
      </div>
      <label className={own.search}>
        <Search size="small" aria-hidden="true" />
        <input value={query} placeholder={t("developerTools.internal.accessSearch")} aria-label={t("developerTools.internal.accessSearch")}
          onChange={(event) => setQuery(event.currentTarget.value)} />
      </label>
      {failed ? <ReadFailed message={t("developerTools.internal.accessLoadFailed")} onRetry={() => setGeneration((value) => value + 1)} /> : null}
      {items ? <button type="button" className={own.groupRow} aria-expanded={open} data-connection-access-group onClick={() => setOpen(!open)}>
        <span>{t("developerTools.internal.sharedPages", { count: items.length })}</span>
        {open ? <ChevronDown size="small" aria-hidden="true" /> : <ChevronRight size="small" aria-hidden="true" />}
      </button> : null}
      {open && items ? <div className={own.pages}>
        {shown.length ? <p className={own.subgroup}>{t("developerTools.internal.chosen")}</p> : null}
        {shown.map((page) => (
          <div key={page.id} className={own.pageRow} data-connection-page={page.id}>
            <PageIconGlyph page={listedPageIcon(pagesById[page.id], page)} size={18} emojiBox={20} />
            <span>{page.title || untitledPageDisplayTitle(listedPageNameKind(page))}</span>
          </div>
        ))}
      </div> : null}
      {editing ? <ConnectionPagesAccessDialog session={session} workspaceId={workspaceId} chosen={new Set((items ?? []).map((page) => page.id))}
        apply={apply} onChanged={() => setGeneration((value) => value + 1)} onClose={() => setEditing(false)} /> : null}
    </section>
  );
}
