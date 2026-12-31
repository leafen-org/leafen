// A login to an outside service by the registration the app carries
// (docs/platform-apps.md "Outside logins"): its answer comes to the person's
// own computer, and this page — Leafen's, around the app's screen — brings it
// to the server (internal/platform/oauth_answer.go). In the Leafen app's
// window the app opens the login in the browser and takes the answer; else its
// person logs in in a tab of the browser and pastes here the address it
// stopped at. Only the window a login was begun in takes its answer: it has
// what the server gave it for that, which no address and no app is told. The
// app hears that it is connected, and never the address, the account or a token.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { windowForAppLogins, type AppLoginAsked, type AppLoginBy } from "@leafen/shared-web/appLogins";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { openWindow, windowBusy, type AppWindow } from "./appWindow";
import { sayAtFoot, sayNoMore } from "./footSaid";
import { element, ownWords } from "./parts";
import { goOutside, inLeafenApp, openBeside } from "./pressedTab";
import { refusal } from "./refusals";
import { withNames, wordsIn } from "./words";

/** One of the app's logins as its person's page is told it, or one more account of theirs in it (its key KEY:NAME); the app itself hears the first five alone (heardLogins). */
export type AppLogin = { key: string; forApp?: boolean; connected: boolean; since?: string; same?: string; account?: string; service?: string; carried?: boolean; held?: { was: string; now: string } };

export type LoginBy = { slug: string; name: string; session: Session; language: string };

/** What the server answers a login begun with (internal/platform/oauth_begun.go loginTold). */
type Begun = { road?: "app" | "paste"; login: string; authorizeUrl?: string } & Partial<AppLoginAsked>;
type Answer = { ok?: boolean; login?: AppLogin; was?: AppLogin; error?: string };

/** A page that has the Leafen app for this one, of another origin: the app's own page around a place in it (seat.ts). */
let byPage: AppLoginBy | undefined;
export const loginsByPage = (by: AppLoginBy | undefined): void => { byPage = by; };
const byApp = (): AppLoginBy | null => byPage ?? windowForAppLogins();

/** Whether the server itself, at the address this page is open at, takes what such a login comes back with: on its own computer, in a browser. */
const comesHere = () => !byApp() && window.location.protocol === "http:" && /^(?:127\.0\.0\.1|localhost)$/u.test(window.location.hostname);

/** Whether a login goes on in a window of this page's, rather than by the page's or a tab's going to the service. */
export const loginInWindow = (carried: readonly CarriedLogin[] | undefined, key: string): CarriedLogin | undefined => (comesHere() ? undefined : carriedOf(carried, key));

/** The login the app carries a registration for that an account is of, by what the app calls it: KEY, or KEY:NAME (internal/outbound/accounts_named.go). */
export function carriedOf(carried: readonly CarriedLogin[] | undefined, key: string): CarriedLogin | undefined {
  const [, of] = /^([\w-]+)(?::[a-zA-Z0-9][\w-]{0,47})?$/u.exec(key) ?? [];
  return carried?.find((login) => login.key === of);
}

/** A login that goes by the registration the app carries, and the host its person logs in at. */
export type CarriedLogin = { key: string; service: string };

/** What an app's screen is told of its logins: not whose account each is, nor where. */
export const heardLogins = (logins: unknown): object[] =>
  (Array.isArray(logins) ? (logins as AppLogin[]) : []).map(({ key, forApp, connected, since, same }) => ({
    key, ...(forApp ? { forApp } : {}), connected, ...(since ? { since } : {}), ...(same ? { same } : {}),
  }));

async function asks(by: LoginBy, key: string, what: string, body: object): Promise<Answer & Begun> {
  const response = await fetchSignedIn(`/a/${by.slug}/_/oauth/${encodeURIComponent(key)}${what}`, { method: "POST",
    headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }, by.session);
  return (await response.json()) as Answer & Begun;
}

/** A login under way by pasting is kept for the tab, not the app: a phone may load the page anew while its person logs in elsewhere. */
const keptName = (slug: string) => `leafen-app-login:${slug}`;
type Kept = { key: string; service: string; begun: Begun; until: number };
const loginStands = 10 * 60_000;

function keep(slug: string, kept: Kept | null): void {
  try {
    if (kept) sessionStorage.setItem(keptName(slug), JSON.stringify(kept));
    else sessionStorage.removeItem(keptName(slug));
  } catch {
    // A browser that keeps nothing for a site: the window stands while the page does.
  }
}

function keptLogin(slug: string): Kept | null {
  try {
    const kept = JSON.parse(sessionStorage.getItem(keptName(slug)) ?? "null") as Kept | null;
    return kept && kept.until > Date.now() && kept.begun.road === "paste" ? kept : null;
  } catch {
    return null;
  }
}

/**
 * Connects a login in a window over the app's screen, and answers whether it
 * is connected. `begun` is one under way already, as the page was loaded anew;
 * `asked` says the app asks for it, and not its person beside it.
 */
export async function connectInWindow(by: LoginBy, key: string, service: string, { begun, asked = true }: { begun?: Begun; asked?: boolean } = {}): Promise<boolean> {
  const text = wordsIn(by.language, "login"), named = (words: string, more: Record<string, string> = {}) => withNames(words, { app: by.name, service, ...more });
  const title = named(text.title);
  let stop = new AbortController();
  let connected: AppLogin | undefined, now: Begun | undefined = begun, first: HTMLElement;
  const button = (label: string, press: () => void, look?: string) => {
    const made = element("button", label, look);
    made.type = "button";
    made.addEventListener("click", press);
    return made;
  };
  await openWindow({ asked, language: by.language, label: title, name: { login: key }, first: () => first, draw: (over) => {
    const said = element("p", "", "problem"), cancel = button(text.cancel, () => over.close());
    said.setAttribute("role", "alert");
    first = cancel;
    const draw = (lines: (HTMLElement | string)[], ...acts: HTMLElement[]) => {
      const row = element("div", undefined, "acts");
      row.append(...acts, cancel);
      over.card.replaceChildren(element("h2", title), ...lines.map((line) => (typeof line === "string" ? element("p", line) : line)), said, row);
    };
    const over_ = (login: AppLogin) => {
      connected = login;
      keep(by.slug, null);
      over.close(true);
    };
    const why = (answer: Answer) => {
      const words: Record<string, string> = { oauth_not_this: text.not_this, oauth_over: text.over, oauth_late: text.late, oauth_refused: text.refused };
      return named(words[answer.error ?? ""] ?? text.failed);
    };
    // Over: it begins anew, by the person's press.
    const ended = (line: string) => {
      keep(by.slug, null);
      now = undefined;
      const again = button(text.again, () => void begins(false), "first");
      draw([], again);
      said.textContent = line;
      again.focus();
    };
    const pastes = (login: Begun) => {
      keep(by.slug, { key, service, begun: login, until: Date.now() + loginStands });
      const open = button(text.open, () => openBeside(login.authorizeUrl ?? ""), "first");
      const label = element("label"), field = element("input");
      field.type = "text";
      field.autocomplete = "off";
      field.spellcheck = false;
      field.dir = "ltr";
      field.placeholder = "http://…";
      label.append(element("span", text.address), field);
      const form = element("form", undefined, "fields");
      form.append(label);
      const status = element("p", "", "muted");
      status.setAttribute("role", "status");
      const brings = async () => {
        const address = field.value.trim();
        if (!address.includes("?") || field.readOnly) return;
        field.readOnly = true;
        said.textContent = "";
        status.textContent = text.checking;
        try {
          const answer = await asks(by, key, "/answer", { login: login.login, address });
          // It is of no use now, and nothing keeps it.
          field.value = "";
          if (answer.ok && answer.login) return over_(answer.login);
          if (answer.error !== "oauth_not_this") return ended(why(answer));
          said.textContent = why(answer);
        } catch {
          said.textContent = text.unreachable;
        }
        status.textContent = "";
        field.readOnly = false;
        field.focus();
      };
      field.addEventListener("input", () => void brings());
      form.addEventListener("submit", (event) => { event.preventDefault(); void brings(); });
      draw([open, element("p", text.stops), form, element("p", text.secret, "muted"), status]);
      first = open;
      open.focus();
    };
    const byTheApp = async (login: Begun, app: AppLoginBy) => {
      const hand = button(text.byHand, () => { stop.abort(); void begins(true); });
      draw([text.browser], hand);
      const { start = "", path = "", host = "", expects = "" } = login;
      const mine = stop = new AbortController();
      const came = await app.goes({ start, path, host, expects }, mine.signal).catch(() => null);
      if (!came || mine.signal.aborted) return;
      if (!came.query) return ended(text.over);
      const answer = await asks(by, key, "/answer", { login: login.login, query: came.query }).catch(() => ({ error: "unreachable" }) as Answer);
      const held = answer.login?.held;
      came.told(answer.login ? { account: (held ? held.now : answer.login.account) ?? "", app: by.name, ...(held ? { held: true } : {}) } : null);
      if (answer.ok && answer.login) over_(answer.login);
      else ended(answer.error === "unreachable" ? text.unreachable : why(answer));
    };
    let left = false;
    over.card.addEventListener("close", () => {
      left = true;
      stop.abort();
      if (!connected && now) void asks(by, key, "/answer", { login: now.login, over: true }).catch(() => undefined);
      if (!connected) keep(by.slug, null);
    });
    const begins = async (byHand: boolean) => {
      said.textContent = "";
      if (now) void asks(by, key, "/answer", { login: now.login, over: true }).catch(() => undefined);
      const app = byHand ? null : byApp();
      try {
        const answer = await asks(by, key, "", { app: Boolean(app), paste: byHand });
        if (left) return;
        if (answer.error === "too_many_accounts") return ended(refusal(by.language, answer.error).message);
        if (!answer.login || !answer.road) return ended(answer.error ? text.failed.replaceAll("{service}", service) : text.unreachable);
        now = answer;
        if (answer.road === "app" && app) await byTheApp(answer, app);
        else pastes(answer);
      } catch {
        ended(text.unreachable);
      }
    };
    draw([element("p", text.checking, "muted")]);
    if (begun) pastes(begun);
    else void begins(false);
  } });
  if (!connected) return false;
  await tellConnected(by, connected);
  return true;
}

/**
 * Says what is connected to what, for a while, with the way to undo it: the
 * service's own page names neither the app nor the server that has the account
 * now. Another account than the one connected is asked about first.
 */
export async function tellConnected(by: LoginBy, login: AppLogin): Promise<void> {
  const told = login.held ? await askWhich(by, login) : login;
  if (told?.connected) sayConnected(by, told);
}

/** Asks which account the login is to be, where another logged in than the one connected. */
async function askWhich(by: LoginBy, login: AppLogin): Promise<AppLogin | null> {
  const text = wordsIn(by.language, "login"), names = { app: by.name, was: login.held?.was ?? "", now: login.held?.now ?? "" };
  let kept: AppLogin | null = null;
  const keepsWas = element("button", withNames(text.keep, names)), replaces = element("button", text.replace, "first");
  const title = withNames(text.heldTitle, names);
  await openWindow({ asked: false, language: by.language, label: title, name: { loginHeld: login.key }, first: () => keepsWas, draw: (over) => {
    const said = element("p", "", "problem");
    said.setAttribute("role", "alert");
    const answers = (button: HTMLButtonElement, replace: boolean) => {
      button.type = "button";
      button.addEventListener("click", async () => {
        said.textContent = "";
        keepsWas.disabled = replaces.disabled = true;
        const answer = await asks(by, login.key, "/held", { replace }).catch(() => ({ error: "unreachable" }) as Answer);
        if (answer.ok) {
          kept = replace ? answer.login ?? null : null;
          over.close(true);
          return;
        }
        said.textContent = answer.error === "unreachable" ? text.unreachable : text.over;
        keepsWas.disabled = replaces.disabled = false;
      });
    };
    answers(keepsWas, false);
    answers(replaces, true);
    const acts = element("div", undefined, "acts");
    acts.append(replaces, keepsWas);
    over.card.replaceChildren(element("h2", title), element("p", withNames(text.heldBody, names)), said, acts);
  } });
  return kept;
}

const saidFor = 15_000;

function sayConnected(by: LoginBy, login: AppLogin): void {
  const text = wordsIn(by.language, "login");
  const before = document.querySelector<HTMLElement>(".login-said");
  if (before) sayNoMore(before);
  const line = element("div", undefined, "login-said"), said = element("p");
  line.setAttribute("role", "status");
  said.append(...namesApart(login.account ? text.came : text.cameUnnamed, { account: login.account ?? "", service: login.service ?? login.key, app: by.name, server: window.location.host }));
  const undo = element("button", text.disconnect), close = element("button", text.close);
  undo.type = close.type = "button";
  let timer = 0;
  const waits = () => { window.clearTimeout(timer); timer = window.setTimeout(() => { if (!line.matches(":hover, :focus-within")) sayNoMore(line); else waits(); }, saidFor); };
  close.addEventListener("click", () => sayNoMore(line));
  undo.addEventListener("click", async () => {
    undo.disabled = true;
    const why = await disconnectLogin(by, login.key, true);
    said.textContent = why ? text.unreachable : text.disconnected;
    if (!why) undo.remove();
    else undo.disabled = false;
    waits();
  });
  line.append(said, undo, close);
  sayAtFoot(line);
  waits();
}

/**
 * Lets go of one account by what the app calls it, any others left as they are, and answers why it wasn't, "" once it is.
 * One the app has for everyone goes as the administrator pressed for it alone.
 */
export async function disconnectLogin(by: Pick<LoginBy, "slug" | "session">, key: string, pressed: boolean): Promise<string> {
  try {
    const response = await fetchSignedIn(`/a/${by.slug}/_/oauth/${encodeURIComponent(key)}${pressed ? "?pressed=true" : ""}`, { method: "DELETE" }, by.session);
    return response.ok ? "" : (((await response.json()) as Answer).error ?? "failed");
  } catch {
    return "unreachable";
  }
}

/** A line's words with the names in it set apart from them: an app's and an account's are others' to write. */
function namesApart(words: string, names: Record<string, string>): (string | HTMLElement)[] {
  return words.split(/(\{\w+\})/u).filter(Boolean).map((part) => {
    const name = names[part.slice(1, -1)];
    if (!part.startsWith("{") || name === undefined) return part;
    const apart = element("bdi", name);
    return ownWords(apart);
  });
}

/**
 * What the page does of logins as it opens: a login its address says has come
 * back (?connected=…) is told, one that waited for its address while the page
 * was loaded anew has its window again, and one the server's administrator
 * came to connect (?connect=…) is begun by their press.
 */
export async function openLogins(by: LoginBy, connects: (key: string) => void): Promise<void> {
  const params = new URLSearchParams(window.location.search), came = params.get("connected"), asked = params.get("connect");
  if (came !== null || asked !== null) {
    params.delete("connected");
    params.delete("connect");
    const rest = params.toString();
    history.replaceState(history.state, "", `${window.location.pathname}${rest ? `?${rest}` : ""}${window.location.hash}`);
  }
  const kept = keptLogin(by.slug);
  if (kept && !(await windowBusy())) {
    await connectInWindow(by, kept.key, kept.service, { begun: kept.begun, asked: false });
    return;
  }
  if (came === null && asked === null) return;
  const logins = await loginsOf(by), back = logins.find((login) => login.key === came);
  if (back) await tellConnected(by, back);
  const begins = logins.find((login) => login.key === asked && !login.connected);
  if (begins) await askToConnect(by, begins, () => connects(begins.key));
}

/** The app's logins as the server has them, none where it doesn't answer. */
async function loginsOf(by: LoginBy): Promise<AppLogin[]> {
  const response = await fetchSignedIn(`/a/${by.slug}/_/oauth`, {}, by.session).catch(() => null);
  return response?.ok ? ((await response.json()) as { logins?: AppLogin[] }).logins ?? [] : [];
}

/** A few seconds, or till the person comes back to the page. */
const aWhile = () => new Promise<void>((resolve) => {
  const done = () => {
    window.clearTimeout(timer);
    window.removeEventListener("focus", done);
    document.removeEventListener("visibilitychange", done);
    resolve();
  };
  const timer = window.setTimeout(done, 3_000);
  window.addEventListener("focus", done);
  document.addEventListener("visibilitychange", done);
});

let followed = 0;

/**
 * Says that a login was connected, as the page would where the browser came
 * back to it: in the Leafen app it is gone through in the browser of the
 * computer or the phone, and the page stays where it is. `was` is the login as
 * it was begun; the last one begun alone is followed, as long as one stands.
 */
export async function followLogin(by: LoginBy, was: AppLogin): Promise<void> {
  const mine = followed += 1;
  for (const until = Date.now() + loginStands; Date.now() < until;) {
    await aWhile();
    if (mine !== followed) return;
    if (document.visibilityState === "hidden") continue;
    const now = (await loginsOf(by)).find((login) => login.key === was.key);
    if (mine !== followed) return;
    if (!now || !(now.held || now.connected && now.since !== was.since) || await windowBusy()) continue;
    await tellConnected(by, now);
    return;
  }
}

/** Connects a login by a press on Leafen's own page: in a window, or by going to its service where the server takes the answer. */
export function connectLogin(by: LoginBy, carried: readonly CarriedLogin[] | undefined, key: string): void {
  const inWindow = loginInWindow(carried, key);
  if (inWindow) {
    void connectInWindow(by, key, inWindow.service, { asked: false });
    return;
  }
  void asks(by, key, "", { inApp: inLeafenApp() }).then((begun) => {
    if (begun.authorizeUrl && !begun.road && goOutside(begun.authorizeUrl) && begun.was) void followLogin(by, begun.was).catch(() => undefined);
  }).catch(() => undefined);
}

/** Has a login begun by a press, where the page was opened for it from elsewhere. */
async function askToConnect(by: LoginBy, login: AppLogin, connects: () => void): Promise<void> {
  const text = wordsIn(by.language, "login"), names = { app: by.name, service: login.service ?? login.key };
  const title = withNames(text.title, names), go = element("button", text.connect, "first"), cancel = element("button", text.cancel);
  let goes = false;
  await openWindow({ asked: false, language: by.language, label: title, name: { login: login.key }, first: () => go, draw: (over: AppWindow) => {
    go.type = cancel.type = "button";
    go.addEventListener("click", () => { goes = true; over.close(true); });
    cancel.addEventListener("click", () => over.close());
    const acts = element("div", undefined, "acts");
    acts.append(go, cancel);
    over.card.append(element("h2", title), element("p", withNames(text.connectBody, names), "muted"), acts);
  } });
  if (goes) connects();
}
