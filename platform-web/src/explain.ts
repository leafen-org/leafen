// Why a part of the app doesn't work here now (explain in the SDK;
// internal/platform/explain.go): the app draws what needs it dimmed, and its
// press has this page say why in a window over the app's screen
// (appWindow.ts), with what its person can do of it. The app hears only that
// the window closed: why, and what its person may do, are not its to know.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { locationShut } from "@leafen/shared-web/appLocation";
import { pressedInApp } from "./appPress";
import { openWindow, windowBusy } from "./appWindow";
import { locationPart } from "./location";
import { element, Refused, refusalOf, unsaid } from "./parts";
import { withNames, wordsIn } from "./words";

type Explained = { part: string; why: string; may?: "let" | "manage" | "ask" | "asked" | "declined"; at?: string; wide?: boolean };
type Why = "not_here" | "not_declared" | "not_approved" | "not_set" | "by_upload" | "location_declined" | "works" | "other";

const whys = new Set(["not_here", "not_declared", "not_approved", "not_set", "by_upload", "location_declined"]);

/**
 * A part's name as people read it, by its name in the manifest; one there are
 * no words for is a feature. What has someone in with no account is told them
 * as what they do there themselves.
 */
function partName(language: string, part: string, forGuest: boolean): string {
  const parts = wordsIn(language, "parts") as Record<string, string>;
  const theirs = wordsIn(language, "partsForGuests") as Record<string, string>;
  return (forGuest && (theirs[part] ?? (part.startsWith("guests.") ? theirs.guests : undefined))) || (parts[part] ?? parts.other!);
}

/** What the window says once it knows: the lines, the first of them why, and what its person can do of it. */
type Said = { lines: string[]; act?: HTMLElement };
type Busy = (button: HTMLButtonElement, work: () => Promise<void>) => void;
type Over = { close: () => void; draw: (said: Said) => void; busy: Busy };
type App = { slug: string; name: string };

/**
 * Says why a part of the app doesn't work, in a window, and is done as it
 * closes; an administrator who opened the part there has the app drawn anew
 * (`letHere`). Only for a press in the app a moment ago, and with no other
 * window standing: without the press it answers not_pressed. The window shows at the
 * press; why comes as the server says it.
 */
export async function explainPart(app: App, asked: unknown, session: Session, language: string, letHere: () => void, inPage = false): Promise<void | "not_pressed"> {
  const now = await asksNow(asked);
  if (typeof now !== "object") return now;
  const { part } = now;
  const text = wordsIn(language, "explain"), needs = wordsIn(language, "needs");
  let came = false;
  await sayWhy(part, language, false, async (over) => {
    const response = await fetchSignedIn(`/a/${app.slug}/_/explain?part=${encodeURIComponent(part)}`, {}, session);
    if (!response.ok) throw await refusalOf(response);
    const told = (await response.json()) as Explained;
    const why: Why = told.why === "" ? "works" : whys.has(told.why) ? (told.why as Why) : "other";
    const press = (label: string, path: string, body: object, done: () => void) => {
      const button = element("button", label, "first");
      button.type = "button";
      button.addEventListener("click", () => over.busy(button, async () => {
        const answered = await fetchSignedIn(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }, session);
        if (!answered.ok) throw await refusalOf(answered);
        done();
      }));
      return button;
    };
    // What the server lets, the page itself may still not have: the browser's no, say, or a place in a page.
    const shut = part === locationPart && (why === "works" || why === "location_declined") ? inPage ? "place" as const : why === "works" && await locationShut() : "";
    if (shut) return { lines: [text[`location_${shut}`]] };
    const said: Said = { lines: [withNames(text[why], { app: app.name })] };
    if (told.may === "let") {
      if (told.wide) said.lines.push(withNames(text.wide, { app: app.name }));
      const opened = { app: `app:${app.slug}`, door: part, open: true };
      said.act = press(text.open, "/a/_platform/api/admin/doors", opened, () => { came = true; over.close(); });
    } else if (told.may === "manage") {
      // What it waits for may be a setting of the server's, elsewhere than on the app's own page there.
      said.act = element("button", told.at === "/server/email" ? text.openMail : needs.manage, "first");
      said.act.addEventListener("click", () => window.location.assign(serverPath(told.at ?? `/server/apps?part=installed&app=${encodeURIComponent(app.slug)}`)));
    } else if (told.may === "ask") {
      said.act = press(needs.ask, `/a/${app.slug}/_/doors/ask`, { door: part }, () => over.draw({ lines: [needs.asked] }));
      said.lines.push(needs.askBack);
    } else if (told.may === "asked") {
      said.lines.push(needs.waiting);
    } else if (told.may === "declined") {
      said.lines.push(needs.declined);
    }
    return said;
  });
  if (came) letHere();
}

/**
 * The same for someone with no account, who hears nothing of the server or who
 * runs it: only what is their own to change or do. `lets` is what the app may
 * do for its guests, and `declined` whether they said no to the location.
 */
export async function explainToGuest(asked: unknown, language: string, lets: Record<string, boolean>, declined: () => boolean): Promise<void | "not_pressed"> {
  const now = await asksNow(asked);
  if (typeof now !== "object") return now;
  const { part } = now;
  const text = wordsIn(language, "explain");
  await sayWhy(part, language, true, async () => {
    if (part in lets && (part === "device.camera" || part === "device.microphone")) return { lines: [text.by_upload] };
    if (part !== locationPart || !lets[part]) return { lines: [text.other] };
    const shut = await locationShut();
    return { lines: [declined() ? text.location_declined_visit : shut ? text[`location_${shut}`] : text.works] };
  });
}

/** Whether a window may say of a part now: its person pressed something in the app, and no other window stands. */
async function asksNow(part: unknown): Promise<{ part: string } | "not_pressed" | undefined> {
  if (typeof part !== "string" || part.length > 100) return undefined;
  if (!(await pressedInApp())) return "not_pressed";
  return (await windowBusy()) ? undefined : { part };
}

/** Draws the window: which part at once, then why and what can be done of it as `read` says them, and its way out. */
async function sayWhy(part: string, language: string, forGuest: boolean, read: (over: Over) => Said | Promise<Said>): Promise<void> {
  const needs = wordsIn(language, "needs");
  const title = withNames(wordsIn(language, "explain").title, { part: partName(language, part, forGuest) });
  const problem = element("p", "", "problem");
  problem.setAttribute("role", "alert");
  const acts = element("div", undefined, "acts");
  const leave = element("button", needs.close);
  leave.type = "button";
  const failed = (error: unknown) => {
    problem.textContent = error instanceof Refused ? unsaid(error.code, needs.failed) : needs.unreachable;
  };
  await openWindow({ asked: true, language, label: title, name: { explains: part }, first: () => leave, draw: (shown) => {
    leave.addEventListener("click", () => shown.close());
    const draw = ({ lines, act }: Said) => {
      acts.replaceChildren(...(act ? [act] : []), leave);
      shown.card.replaceChildren(element("h2", title), ...lines.map((line, index) => element("p", line, index ? "muted" : undefined)), problem, acts);
    };
    const busy: Busy = (button, work) => {
      problem.textContent = "";
      button.disabled = leave.disabled = true;
      shown.card.setAttribute("aria-busy", "true");
      void work().catch(failed).finally(() => {
        shown.card.removeAttribute("aria-busy");
        button.disabled = leave.disabled = false;
        if (leave.isConnected) leave.focus();
      });
    };
    const said = read({ close: () => shown.close(true), draw, busy });
    if (!(said instanceof Promise)) return draw(said);
    draw({ lines: [] });
    shown.card.setAttribute("aria-busy", "true");
    void said.then((known) => {
      if (!shown.card.isConnected) return;
      draw(known);
      // A press begun before its button came isn't one of it.
      shown.shown();
    }).catch(failed).finally(() => shown.card.removeAttribute("aria-busy"));
  } });
}
