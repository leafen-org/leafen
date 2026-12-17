import type { GraphView } from "@/contentGraph";
import { useProductPages } from "@/components/product/productPagesContext";
import { i18next } from "@/i18n";
import { useOptionalProductToast } from "@/lib/productToast";
import { workspaceMembershipBounds } from "@/workspaceMembershipWire.generated";
import { SIDEBAR_HOME_TAB, addSidebarView, canAddSidebarView, changeSidebarView, newSidebarTabId } from "./sidebarLayoutModel";
import { sidebarSectionSettings, sidebarSectionTemplate } from "./sidebarSectionSettings";
import { changeSidebarLayout, useSidebarLayout } from "./useSidebarLayout";

/**
 * A view tab's "사이드바에 보기 추가": the
 * view's rows become a section after the sidebar's shown sections, with the
 * view's settings to start with (sidebarSectionSettings), headed
 * "〈보기〉 · 〈데이터베이스〉", or the database alone for a view never named (sidebarViewHeading). None where nobody is signed
 * in, the page holding the database is unknown, or the sidebar's layout isn't
 * read yet; a tab already holding its ten views says so.
 */
export function useViewToSidebar(holderPageId: string | undefined) {
  const pages = useProductPages();
  const session = pages?.session ?? null, workspaceId = pages?.workspaceId ?? null;
  const sections = useSidebarLayout(session, workspaceId);
  const toast = useOptionalProductToast();
  if (!session || !workspaceId || !holderPageId || !sections.loaded) return null;
  return (view: GraphView) => {
    if (!canAddSidebarView(sections.layout, SIDEBAR_HOME_TAB)) {
      toast?.notify(i18next.t("sidebar:viewsFull", { count: workspaceMembershipBounds.sidebarViewsPerTab, limit: workspaceMembershipBounds.sidebarViewsPerTab }), "error");
      return;
    }
    const key = newSidebarTabId(), place = { pageId: holderPageId, dataSourceId: view.dataSourceId };
    sections.change(addSidebarView(sections.layout, SIDEBAR_HOME_TAB, { key, ...place, ...sidebarSectionSettings(view) }));
    // The template its new rows start from, once its database's are read.
    void sidebarSectionTemplate(session, place, view).then((template) => template.templateId
      ? changeSidebarLayout(session, workspaceId, (layout) => changeSidebarView(layout, SIDEBAR_HOME_TAB, `view:${key}`, template))
      : undefined).catch(() => undefined);
  };
}

/**
 * Why a view can't become a sidebar section:
 * a board, or a table, list, gallery or timeline grouped, because grouped
 * views aren't taken there; a calendar or a map, because its kind isn't. An
 * ungrouped table, list, gallery, timeline or feed may be added.
 */
export type SidebarViewRefusal = "grouped" | "calendar" | "map";

export function sidebarViewRefusal(view: Pick<GraphView, "type" | "config">): SidebarViewRefusal | null {
  if (view.type === "calendar") return "calendar";
  if (view.type === "map") return "map";
  return view.type === "board" || typeof view.config.groupBy === "string" ? "grouped" : null;
}

/**
 * Whether a sidebar section can show a view: one it would refuse to take
 * (sidebarViewRefusal), a form, a chart or a dashboard, which have no rows
 * to list, can't be put on the sidebar, chosen in a section's "보기 ›" nor
 * be what a new section starts with.
 */
export function sidebarTakesView(view: Pick<GraphView, "type" | "config">): boolean {
  return view.type !== "form" && view.type !== "chart" && view.type !== "dashboard" && sidebarViewRefusal(view) === null;
}

/**
 * Whether a view's "사이드바에 보기 추가" is dimmed (sidebarTakesView), and the tip saying why
 * where there is one: a form's, a chart's or a dashboard's row faded, a grouped view's, a calendar's or a map's with its reason
 * (sidebarViewRefusal) — a view tab's menu and a dashboard widget's alike
 */
export function sidebarViewDimmed(view: Pick<GraphView, "type" | "config">, labels: Parameters<typeof sidebarRefusalLabel>[1]) {
  return { disabled: !sidebarTakesView(view), reason: sidebarRefusalLabel(sidebarViewRefusal(view), labels) };
}

/** The tip for a refusal, in the reader's language. */
export function sidebarRefusalLabel(refusal: SidebarViewRefusal | null, labels: {
  sidebarGroupedUnsupported: string; sidebarCalendarUnsupported: string; sidebarMapUnsupported: string;
}): string | undefined {
  if (refusal === "grouped") return labels.sidebarGroupedUnsupported;
  if (refusal === "calendar") return labels.sidebarCalendarUnsupported;
  return refusal === "map" ? labels.sidebarMapUnsupported : undefined;
}
