import { requestSettingsWindow } from "./settingsWindowRequest";

// "플러그인 추가" asked for from another screen — a page plugin's "not
// installed" notice, the import screen's "앱 더 찾기" —: the settings window
// opens at 조직's page plugins and the button is pressed there once, as its
// tab first shows. A request no tab takes soon (its person doesn't
// administer the organization) lapses, rather than opening later.
const LASTS_MS = 10_000;
let askedAt = 0;
const takers = new Set<() => void>();

/** Opens 조직's page plugins with "플러그인 추가" pressed. */
export function requestAddPlugin() {
  askedAt = Date.now();
  requestSettingsWindow({ section: "organization", part: "apps" });
  for (const take of takers) take();
}

/** Whether "플러그인 추가" was asked for and not yet taken; taking it ends it. */
export function takeAddPluginRequest() {
  const asked = askedAt > 0 && Date.now() - askedAt < LASTS_MS;
  askedAt = 0;
  return asked;
}

/** Calls `take` when "플러그인 추가" is asked for while the page plugins show. */
export function onAddPluginRequest(take: () => void): () => void {
  takers.add(take);
  return () => takers.delete(take);
}
