import type { GraphView } from "@/contentGraph";
import { withoutLinkedStarter } from "@/lib/databaseStarterLinked";
import { configKeepingTitle } from "@/lib/databaseTitleSetting";

/**
 * A view taking after one of its source's views: that view's layout, its
 * name just as it was typed and its settings, without what marked it waiting
 * in "새 보기" — but for whether the title shows, its own database's setting
 * (databaseTitleSetting.ts). Picked in a linked view's "새 보기" (DatabaseLinkedStarter)
 * or under a new view's "〈소스〉의 조회수" (adoptSourceViewOperations): a
 * view named "  zl  " is copied "  zl  ", its spaces kept. A view turned
 * into a dashboard gives its first widget the same copy
 * (turnViewIntoDashboard): "  w1956 보기  " and " w1956 둘째   " become
 * widgets of those very names.
 */
export function viewTakenAfter(view: GraphView, saved: GraphView): GraphView {
  return { ...view, type: saved.type, name: saved.name, config: configKeepingTitle(view, withoutLinkedStarter(saved.config)) };
}
