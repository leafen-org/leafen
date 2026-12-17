import { useRef } from "react";
import { collectContentGraphStructure } from "@/lib/authenticatedContentGraph";
import type { DatabaseContainerSource } from "@/lib/databaseContainerPicker";
import type { Session } from "@/types";
import type { SidebarLayout, SidebarLayoutView } from "@/workspaceMembershipWire.generated";
import { addSidebarView, changeSidebarView, newSidebarTabId, sidebarTabSections } from "./sidebarLayoutModel";
import { sidebarSectionSettings, sidebarSectionTemplate, type SectionView } from "./sidebarSectionSettings";
import { sidebarTakesView } from "./useViewToSidebar";

/** The layout as it is now and what keeps a change to it, for what a section learns after the press that made it. */
export type SidebarLayoutNow = { readonly current: { layout: SidebarLayout | null; change(layout: SidebarLayout): unknown } };

export function useSidebarLayoutNow(layout: SidebarLayout | null, change: (layout: SidebarLayout) => unknown): SidebarLayoutNow {
  const now = useRef({ layout, change });
  now.current = { layout, change };
  return now;
}

/**
 * The view of a data source a section starts with: its first one a section
 * can show (sidebarTakesView) that none of `shown` is — the views other
 * sections list already —, else its first one it can show, else its first
 * one. The list of sources gives each source's first view alone, so the
 * others are read only where that one won't do, and it stays when the server
 * doesn't give them.
 */
async function firstSidebarView(session: Session, source: DatabaseContainerSource, shown: ReadonlySet<string>): Promise<SectionView> {
  const first = firstSourceView(source);
  if (sidebarTakesView(first) && !shown.has(first.id)) return first;
  const read = await collectContentGraphStructure(session, source.pageId).catch(() => null);
  const taken = (read?.graph.views ?? [])
    .filter((view) => view.dataSourceId === source.dataSourceId && sidebarTakesView(view))
    .sort((left, right) => (left.position < right.position ? -1 : left.position > right.position ? 1 : 0));
  return taken.find((view) => !shown.has(view.id)) ?? taken[0] ?? first;
}

function firstSourceView(source: DatabaseContainerSource): SectionView {
  return { id: source.viewId, type: source.viewType, config: source.viewConfig };
}

/**
 * What a section shown with a source's first view at the press learns after
 * it: the view it starts with, where that is another (firstSidebarView), and
 * the template its new rows start from; null for nothing to change.
 */
export async function sidebarSectionLearned(session: Session, source: DatabaseContainerSource, shown: ReadonlySet<string> = new Set()):
  Promise<{ view: SectionView | null; change: Partial<SidebarLayoutView> } | null> {
  const view = await firstSidebarView(session, source, shown);
  const template = await sidebarSectionTemplate(session, source, view);
  const other = view.id === source.viewId ? null : view;
  return other || template.templateId ? { view: other, change: { ...(other ? { viewId: other.id } : {}), ...template } } : null;
}

/**
 * Puts a data source on the sidebar as a section ("섹션 추가" → "데이터베이스
 * 보기"): there at once with the source's first view and that view's settings
 * (sidebarSectionSettings), then with the view it starts with and its
 * template once those are known (sidebarSectionLearned).
 */
export function addSidebarSource(session: Session, source: DatabaseContainerSource, tab: string, now: SidebarLayoutNow) {
  const { layout, change } = now.current;
  if (!layout) return;
  const key = newSidebarTabId();
  const shown = new Set(sidebarTabSections(layout, tab).flatMap(({ view }) => (view?.dataSourceId === source.dataSourceId ? [view.viewId] : [])));
  change(addSidebarView(layout, tab, { key, pageId: source.pageId, dataSourceId: source.dataSourceId, ...sidebarSectionSettings(firstSourceView(source)) }));
  void sidebarSectionLearned(session, source, shown).then((learned) => {
    const latest = now.current;
    // Taken off or changed meanwhile, or another layout's turn: nothing to settle.
    const added = latest.layout && sidebarTabSections(latest.layout, tab).find(({ view }) => view?.key === key)?.view;
    if (!learned || !latest.layout || added?.viewId !== source.viewId) return;
    latest.change(changeSidebarView(latest.layout, tab, `view:${key}`, { ...(learned.view ? sidebarSectionSettings(learned.view) : {}), ...learned.change }));
  });
}
