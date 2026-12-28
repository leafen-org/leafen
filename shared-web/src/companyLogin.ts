// An account a company's single sign-on or directory made has no password
// anyone knows: its person proves it is them by their company's login, gone
// through again (internal/app/reauth_sso.go). The screen that asks begins one
// for its action, opens the address it is given in a window of its own, and
// sends the code that window comes back with, beside the ticket it began
// with, in the request it asked for.
//
// In the app no window comes back to the page, and some logins refuse a web
// view: the login goes on in the computer's browser. The app's own page has
// it do so by the app itself (web/src/lib/appSignIn.ts); a service's screen in
// a tab of the app's window tells the app which login it began, on its root
// element as it does its state (tabState.ts), and hears what came back in an
// event (desktop/window_tab_logins.go).
import type { AccountReauthSSOBegun } from "./authWire.generated";
import { inAppWindow, windowTakesLogins } from "./appWindow";
import { randomUUID } from "./browserCrypto";
import { isPackagedClient } from "./packagedOrigins";
import { signInWindowEnded, type SignInWord } from "./signInWindow";
import { openTabAhead, sendTabOn } from "./tabAhead";
import { holdsTab } from "./tabRest";

/** What a company's login gone through again gives the request it was asked for. */
export type CompanyLoginAnswer = { ssoTicket: string; ssoCode: string; ssoVerifier?: string };

/** What the window's last page says (internal/app/reauth_sso.go ssoReauthWord). */
const WORD = "leafen:reauth";

/**
 * Where such a login goes on from this page: in a window of the browser's
 * beside it, in the computer's browser by the app whose window the page is in,
 * or nowhere — an app from before, whose window can't, or a frame of the
 * phone app's, whose browser is another.
 */
export function companyLoginRoad(): "window" | "app" | "none" {
  if (window.parent !== window || isPackagedClient()) return "none";
  if (inAppWindow()) return windowTakesLogins() ? "app" : "none";
  return "window";
}

/** The window the login goes on in, opened while the press still counts; null where the browser keeps it from opening. */
export function openCompanyLoginWindow(): Window | null {
  return openTabAhead("leafen-company-login", "popup,width=520,height=720");
}

/**
 * Goes through the company's login in a window already opened: what it
 * brought back. `left` is told where the person came back without finishing;
 * the login may still finish in its window after, which answers all the same,
 * until `signal` ends the wait.
 */
export function goThroughCompanyLogin(popup: Window, begin: () => Promise<AccountReauthSSOBegun>, signal: AbortSignal, left: () => void): Promise<CompanyLoginAnswer> {
  return new Promise((resolve, reject) => {
    signal.addEventListener("abort", () => { popup.close(); reject(signal.reason); }, { once: true });
    void begin().then(async (begun) => {
      if (signal.aborted) return;
      let code = "";
      const matches = (word: SignInWord) => {
        if (signal.aborted || word.type !== WORD || word.request !== begun.request || typeof word.code !== "string") return false;
        code = word.code;
        return true;
      };
      const answer = () => resolve({ ssoTicket: begun.ticket, ssoCode: code });
      sendTabOn(popup, begun.start);
      await signInWindowEnded(popup, { matches, late: answer });
      if (signal.aborted) return;
      if (code) answer();
      else left();
    }).catch((failure: unknown) => {
      popup.close();
      reject(failure);
    });
  });
}

export const TAB_LOGIN_MARK = "data-leafen-tab-login", TAB_LOGIN_EVENT = "leafen:tab-login";
type TabLoginAnswer = { ask?: string; code?: string; verifier?: string };

/**
 * Goes through the login in the computer's browser, by the app whose window
 * this page is in (companyLoginRoad "app"): what it brought back. `left` is
 * told as for a window (goThroughCompanyLogin): the browser doesn't say that
 * its tab was closed, so it is once the person is back at the app without it.
 */
export function goThroughCompanyLoginByApp(begin: () => Promise<AccountReauthSSOBegun>, signal: AbortSignal, left: () => void): Promise<CompanyLoginAnswer> {
  const ask = randomUUID(), root = document.documentElement;
  const say = (what: object) => root.setAttribute(TAB_LOGIN_MARK, JSON.stringify({ ask, ...what }));
  return new Promise((resolve, reject) => {
    let ticket = "";
    // The tab stays as it is while the browser has the person.
    const letGo = [holdsTab(() => true)];
    const done = () => { for (const each of letGo.splice(0)) each(); };
    const heard = (event: Event) => {
      const answer = JSON.parse(String((event as CustomEvent<unknown>).detail)) as TabLoginAnswer;
      if (answer.ask !== ask) return;
      if (!answer.code) return left();
      done();
      resolve({ ssoTicket: ticket, ssoCode: answer.code, ssoVerifier: answer.verifier });
    };
    window.addEventListener(TAB_LOGIN_EVENT, heard);
    letGo.push(() => window.removeEventListener(TAB_LOGIN_EVENT, heard), whenBackWithout(left));
    signal.addEventListener("abort", () => { done(); if (ticket) say({ ends: true }); reject(signal.reason); }, { once: true });
    void begin().then((begun) => {
      if (signal.aborted) return;
      ticket = begun.ticket;
      say({ start: begun.start });
    }).catch((failure: unknown) => { done(); reject(failure); });
  });
}

/** Between the person's coming back to the app and what the browser brought, which may come a moment after. */
const BACK_FIRST_MS = 1500;

/** Tells once the person comes back to the app's window from the browser and nothing came with them; returns what ends it. */
export function whenBackWithout(told: () => void): () => void {
  let timer = 0;
  const back = () => { window.clearTimeout(timer); timer = window.setTimeout(told, BACK_FIRST_MS); };
  const away = () => { window.clearTimeout(timer); window.addEventListener("focus", back); };
  window.addEventListener("blur", away);
  return () => { window.clearTimeout(timer); window.removeEventListener("blur", away); window.removeEventListener("focus", back); };
}
