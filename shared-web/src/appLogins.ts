// A login of an installed app's by the registration the app carries
// (platform-web/src/login.ts) comes back to the person's own computer. Where
// the page is in the Leafen app's window there, the app opens the login in the
// computer's browser, takes what it comes back with, and gives it to this page
// alone: a page in a tab of the window's, or a frame of this very server's on
// one, says what to open on the tab's root element and hears of it in an
// event, as of a company's login gone through again (companyLogin.ts,
// desktop/window_tab_logins.go).
import { APP_WINDOW_LOGINS_MARK } from "./appWindow";
import { randomUUID } from "./browserCrypto";
import { TAB_LOGIN_EVENT, TAB_LOGIN_MARK } from "./companyLogin";
import { holdsTab } from "./tabRest";

/** What the server has the Leafen app open, listen at and wait for (internal/platform/oauth_begun.go). */
export type AppLoginAsked = { start: string; path: string; host: string; expects: string };

/** How such a login goes on by the Leafen app: what it came back with, "" for nothing; told is said on the page the browser is left at. */
export type AppLoginBy = {
  goes(asked: AppLoginAsked, signal: AbortSignal): Promise<{ query: string; told(came: AppLoginCame | null): void }>;
};
/** Whose account it is and which app has it; or, held, which app has another account's still, till its person chose. */
export type AppLoginCame = { account: string; app: string; held?: boolean };

/** The tab's own page, of this very server around this one, where its app takes apps' logins; null elsewhere, and in an app from before. */
export function windowForAppLogins(): AppLoginBy | null {
  let page: Window = window;
  try {
    while (page.parent !== page) {
      page = page.parent;
      void page.document.documentElement;
    }
    const kinds = page.document.documentElement.getAttribute(APP_WINDOW_LOGINS_MARK);
    return kinds?.split(" ").includes("apps") ? { goes: (asked, signal) => goesByTab(page, asked, signal) } : null;
  } catch {
    // Another origin's page around this one.
    return null;
  }
}

function goesByTab(page: Window, asked: AppLoginAsked, signal: AbortSignal): ReturnType<AppLoginBy["goes"]> {
  const ask = randomUUID(), root = page.document.documentElement;
  const say = (what: object) => root.setAttribute(TAB_LOGIN_MARK, JSON.stringify({ ask, ...what }));
  return new Promise((resolve, reject) => {
    // The tab stays as it is while the browser has the person.
    const letGo = [holdsTab(() => true)];
    const done = () => { for (const each of letGo.splice(0)) each(); };
    const heard = (event: Event) => {
      const answer = JSON.parse(String((event as CustomEvent<unknown>).detail)) as { ask?: string; query?: string };
      if (answer.ask !== ask) return;
      done();
      resolve({ query: answer.query ?? "", told: (came) => say({ came: came ?? {} }) });
    };
    page.addEventListener(TAB_LOGIN_EVENT, heard);
    letGo.push(() => page.removeEventListener(TAB_LOGIN_EVENT, heard));
    signal.addEventListener("abort", () => {
      done();
      say({ ends: true });
      reject(signal.reason);
    }, { once: true });
    say(asked);
  });
}
