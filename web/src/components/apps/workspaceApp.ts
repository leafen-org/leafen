import { pushRoute } from "@/lib/router";

/**
 * The app that keeps an app's own workspace, as the pages are told of it: the
 * slug of where it opens, and whether it is an app of the platform — whose
 * screen is at /a/<slug>/, a page of its own — or a page plugin, whose page
 * is in the pages at /apps/<slug>.
 */
export type WorkspaceApp = { slug: string; platform: boolean };

/**
 * A workspace's app as the person's list of workspaces gives it (the
 * platform's apps' places named "platform:" and the app's id) or as the card
 * of a page they can't open is told it (`appPlatform`); none where it opens
 * nowhere.
 */
export function workspaceAppOf(workspace?: { appSlug?: string; appInstallId?: string; appPlatform?: boolean }): WorkspaceApp | undefined {
  if (!workspace?.appSlug) return undefined;
  return { slug: workspace.appSlug, platform: keptByPlatformApp(workspace) };
}

/**
 * Whether the app that keeps a workspace is an app of the platform, which
 * its words call an app, rather than a page plugin — known even where it
 * opens nowhere.
 */
export function keptByPlatformApp(workspace?: { appInstallId?: string; appPlatform?: boolean }) {
  return workspace?.appPlatform === true || Boolean(workspace?.appInstallId?.startsWith("platform:"));
}

/** Opens the app where it is: a platform app's screen as a page of its own, a page plugin's page here. */
export function openWorkspaceApp(app: WorkspaceApp) {
  pushRoute(app.platform ? `/a/${app.slug}/` : `/apps/${app.slug}`);
}
