// A page outside Leafen an app's screen opens in a new tab as its person
// presses for one (openOutside; the manifest's network.outside). The server
// says whether it may (internal/platform/outside_pages.go): the app's list,
// the organization's data rules, and the switch that shuts every app's ways
// out. The tab opens at the press (pressedTab.ts), as a browser lets no page
// open one later, and goes on once the server answered, or closes. It has no
// hold on this page — no opener, and no address of where it was opened from.
import { pressedInApp, pressedToOpen } from "./appPress";
import { goOutside, pressedTab } from "./pressedTab";
import { refusal } from "./refusals";

/** How the page around a screen asks the server, by whom its screen is for: its answer, or why not. */
type Asks = (body: { url: string; tab?: string }) => Promise<{ ok: boolean; answer: Record<string, unknown> }>;

/** Opens the page a screen asked for, and answers what the screen is told of it. */
export async function openOutside(slug: string, language: string, url: unknown, ask: Asks): Promise<object> {
  const no = (code: unknown, message?: unknown, cause?: unknown) => ({ ok: false, ...refusal(language, code, message, { cause }) });
  // Read here too, so nothing but a web page's address ever reaches the new tab.
  const read = typeof url === "string" && URL.canParse(url) ? new URL(url) : undefined;
  if (!read || !/^https?:$/u.test(read.protocol) || read.username || read.password) return no(await pressedInApp() ? "request" : "outside_not_pressed");
  const { pressed, tab } = await pressedTab(slug, pressedToOpen);
  if (!pressed) return no("outside_not_pressed");
  try {
    const { ok, answer } = await ask({ url: read.href, tab: tab?.key });
    if (!ok || typeof answer.url !== "string" || !/^https?:\/\//iu.test(answer.url)) {
      tab?.close();
      return no(ok ? "failed" : answer.error, answer.message, answer.cause);
    }
    if (tab) tab.goes(answer.url, answer.sent);
    else if (!goOutside(answer.url)) return no("outside_not_pressed");
    return { ok: true };
  } catch {
    tab?.close();
    return no("unreachable");
  }
}
