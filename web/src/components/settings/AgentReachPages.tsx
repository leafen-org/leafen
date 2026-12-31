import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, throwInvalidBootstrapContinuation } from "@/api";
import { AppSelect } from "@/components/AppSelect";
import { ConnectionPagesAccessDialog } from "@/components/developers/ConnectionPagesAccessDialog";
import { PageIconGlyph } from "@/components/page/PageIcon";
import { PageTitleText } from "@/components/page/TitleWithCustomEmoji";
import { ProductPagesContext, type ProductPages, useProductPages } from "@/components/product/productPagesContext";
import { type AgentReach, REACH_MOST_PAGES } from "@/lib/agentReach";
import { collectBootstrapPages } from "@/lib/bootstrapCollection";
import { createNativeTeamspaceBrowser } from "@/lib/nativeTeamspaceBrowser";
import { readUntilServerAnswers } from "@/lib/serverReach";
import { keepTeamspaces, readKeptTeamspaces, readTeamspacesShared, readWorkspaceTeamspaces } from "@/lib/workspaceTeamspaces";
import type { Bootstrap, Session } from "@/types";
import css from "./AgentReach.module.css";

/** The person's page list read whole, for a window with none around it. */
async function readPages(session: Session, signal: AbortSignal): Promise<ProductPages> {
  const read: { last: Partial<Bootstrap> } = { last: {} };
  await collectBootstrapPages({ session, signal, readPage: api.bootstrap, onSnapshot: (snapshot) => { read.last = snapshot; },
    onInvalidContinuation: throwInvalidBootstrapContinuation });
  const { pages = [], workspaces = [], sharedPageIds, workspaceWidePageIds } = read.last;
  return { pages, mentionPages: pages, workspaces, sharedPageIds, workspaceWidePageIds, setData: () => undefined };
}

/**
 * The pages to choose from: the product's own list where there is one, else
 * — on the start screen, in the first run — one read here once they are
 * wanted, null until then, with the workspace's teamspaces where this device
 * has none of them yet.
 */
function usePagesToChoose(session: Session, workspaceId: string, wanted: boolean): ProductPages | null {
  const product = useProductPages();
  const [read, setRead] = useState<ProductPages | null>(null);
  const reads = !product && !read && wanted;
  useEffect(() => {
    if (!reads) return;
    const reading = new AbortController();
    const stop = readUntilServerAnswers(() => readPages(session, reading.signal), setRead);
    return () => { reading.abort(); stop(); };
  }, [reads, session]);
  const workspace = read?.workspaces?.find((each) => each.id === workspaceId);
  useEffect(() => {
    if (!workspace || workspace.guest || readKeptTeamspaces(session.user.id, workspace.id)) return;
    const context = { generation: 1, session, workspaceId: workspace.id };
    return readUntilServerAnswers(() => readTeamspacesShared(`${session.user.id}\u0000${workspace.id}`,
      () => readWorkspaceTeamspaces(createNativeTeamspaceBrowser({ getContext: () => context }))),
    (teamspaces) => { if (teamspaces) keepTeamspaces(session.user.id, workspace.id, teamspaces); });
  }, [session, workspace]);
  return product ?? read;
}

/**
 * The pages an agent, or a key made by hand, is kept to: the ones chosen, and
 * the window that chooses them, all in one workspace, as a connection kept to
 * pages is one workspace's. `listed` false draws the window alone, for a
 * question that goes while it is open, as no window opens over a question.
 */
export function AgentReachPages({ session, reach, oneWorkspace = false, listed = true, onChange, picking, onPicking }: {
  session: Session;
  reach: AgentReach & { chosen: true };
  /** The workspace is given: a key made by hand is made in it. */
  oneWorkspace?: boolean;
  listed?: boolean;
  onChange(reach: AgentReach): void;
  picking: boolean;
  onPicking(picking: boolean): void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const source = usePagesToChoose(session, reach.workspaceId, picking);
  const workspaces = oneWorkspace ? [] : source?.workspaces ?? [];
  const chosen = useMemo(() => new Set(reach.pages.map((page) => page.id)), [reach.pages]);
  async function keep(pageIds: string[]) {
    if (pageIds.length > REACH_MOST_PAGES) throw new Error("more pages than a connection is kept to");
    const pages = new Map((source?.pages ?? []).map((page) => [page.id, page] as const));
    onChange({ ...reach, pages: pageIds.flatMap((id) => pages.get(id) ?? []) });
  }
  const picker = picking ? (
    <ProductPagesContext.Provider value={source}>
      <ConnectionPagesAccessDialog session={session} workspaceId={reach.workspaceId} chosen={chosen} applyAll={keep}
        failedText={t("agents.reach.tooMany", { count: REACH_MOST_PAGES })} onChanged={() => undefined} onClose={() => onPicking(false)} />
    </ProductPagesContext.Provider>
  ) : null;
  if (!listed) return picker;
  return (
    <div className={css.pages}>
      {reach.pages.length ? (
        <ul className={css.list} aria-label={t("agents.reach.chosen")}>
          {reach.pages.map((page) => (
            <li key={page.id} data-agent-reach-page={page.id}>
              <PageIconGlyph page={page} size={18} emojiBox={20} />
              <span><PageTitleText page={page} /></span>
            </li>
          ))}
        </ul>
      ) : <p className={css.note} data-agent-reach-none>{t("agents.reach.noneChosen")}</p>}
      <div className={css.actions}>
        <button type="button" className={css.choose} onClick={() => onPicking(true)} data-agent-reach-choose>
          {t("agents.reach.choose")}
        </button>
        {workspaces.length > 1 ? (
          // Pages of one workspace: another one starts the choice again.
          <AppSelect look="value" plain="ticked" aria-label={t("agents.reach.workspace")} value={reach.workspaceId}
            onChange={(event) => onChange({ chosen: true, workspaceId: event.target.value, pages: [] })}>
            {workspaces.map((workspace) => <option key={workspace.id} value={workspace.id}>{workspace.name}</option>)}
          </AppSelect>
        ) : null}
      </div>
      {picker}
    </div>
  );
}
