import type { GraphView } from "@/contentGraph";

/*
 * Whether a database shows its data source's title over its tabs is one
 * setting of the database, not of each of its views: a tab's "데이터 소스
 * 제목 숨기기"/"… 표시", the
 * title's "제목 숨기기" and the "데이터 소스 제목 표시" switch in any view's
 * settings, a dashboard's too, change every tab of that database and no
 * other — not a linked database of the same source, which has its own; a
 * view added afterwards takes it (a board, then a list, added to a database
 * whose title is hidden shows its tabs alone, its switch off; a dashboard
 * added to one showing it keeps it shown, its switch on).
 *
 * Leafen keeps it on each view (showDataSourceTitle false where hidden), as
 * the server, the API and an agent read it on whichever view they name. A
 * change of it on one tab is written to all its database's tabs at once
 * (databaseTitleShown.ts), and a view made in a database, or given settings
 * from another database's view, takes its database's.
 */

/** Whether the view shows its data source's title: until set not to. */
export function dataSourceTitleShown(view: Pick<GraphView, "config">) {
  return view.config.showDataSourceTitle !== false;
}

/** Settings showing the data source's title or not. */
export function configWithTitleShown(config: Record<string, unknown>, shown: boolean): Record<string, unknown> {
  const { showDataSourceTitle: _setting, ...rest } = config;
  return shown ? rest : { ...rest, showDataSourceTitle: false };
}

/** The view showing its data source's title or not, itself where it already does so. */
export function withDataSourceTitleShown(view: GraphView, shown: boolean): GraphView {
  return dataSourceTitleShown(view) === shown ? view : { ...view, config: configWithTitleShown(view.config, shown) };
}

/**
 * Settings a view takes from elsewhere — another database's view it takes
 * after, a source's first settings — with the title setting of its own
 * database, which it has already.
 */
export function configKeepingTitle(view: Pick<GraphView, "config">, config: Record<string, unknown>) {
  return configWithTitleShown(config, dataSourceTitleShown(view));
}

/**
 * A new view's settings with its database's title setting, read off its
 * first tab, unless what made it set the title itself; a database with no
 * tab yet leaves them as they are.
 */
export function newViewTitleConfig(tabs: readonly GraphView[], config: Record<string, unknown>, given?: Record<string, unknown>) {
  if (!tabs.length || (given && "showDataSourceTitle" in given)) return config;
  return configKeepingTitle(tabs[0], config);
}
