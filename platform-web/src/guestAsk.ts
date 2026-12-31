// An app's screen asks for a guest link (guestLink in the SDK), and only
// asks: what lets the app take guests is this page's, over the app's screen,
// in Leafen's words and answered by the person's own press here. While guests
// are off, the server's administrator lets them in this window, which then
// shows the link made (guestLink.ts); anyone else sends the administrators a request; and while the
// server blocks every app's guest links it says so. The app hears the link,
// or why there is none, never what stood in the window.
import { pressedInFrame } from "@leafen/shared-web/appPress";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { appFrame, notPressed, pressedInApp } from "./appPress";
import { openWindow, windowBusy } from "./appWindow";
import { drawLink, showLink, type GuestLink } from "./guestLink";
import { onlyHere, showOnlyHere, type SaidOnlyHere, type Shows } from "./onlyHere";
import { element, Refused, refusalOf, unsaid } from "./parts";
import { refusal } from "./refusals";
import { asksAgainSaid, withApp, wordsIn } from "./words";

/** What the person may do of an app's guests, as the server says with its refusal (internal/platform/guest_lets.go). */
type May = "let" | "ask" | "asked" | "declined" | "unblock" | undefined;
type App = { slug: string; name: string };
/** What the app's screen is told: the link, or a refusal. */
type Told = { ok: true; link: GuestLink } | { ok: false; error: string; message: string };
type Made = { told: Told; may?: May; blocked?: boolean; here?: SaidOnlyHere;
  /** How many people letting it take them asks again. */
  asksAgain?: number };

const post = (path: string, session: Session, body: object = {}) =>
  fetchSignedIn(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }, session);

/**
 * Makes a guest link as the app's screen asked. Where it can't, `elsewhere`
 * stands for the window where there is no place for one: in a page's place
 * the app's own page is where it is let. An app's screen that asks without a
 * press in it a moment ago is refused, and shows no one a window; so is one
 * that asks while another window stands, or right after one closed
 * (appWindow.ts). The window gone, the app's screen has the focus again
 * before it hears. Over plain http, where the browser gives an app no
 * clipboard, a link made at once is shown in a window too.
 */
export async function guestLinkFor(app: App, asked: { room: unknown; minutes: unknown }, session: Session, language: string, shows: Shows, elsewhere?: () => void): Promise<Told> {
  const inIt = await pressedInFrame(appFrame());
  // What the person gave the app before is spent on a window alone, not on a link made at once.
  const pressed = async () => inIt || await pressedInApp();
  const make = async (): Promise<Made> => {
    try {
      const response = await post(`/a/${app.slug}/_/guests`, session, { room: asked.room, minutes: asked.minutes });
      const body = (await response.json()) as GuestLink & { error?: unknown; message?: unknown; may?: May; asksAgain?: number } & SaidOnlyHere;
      if (response.ok) return { told: { ok: true, link: body } };
      if (body.onlyHere === true) return { told: onlyHere(language, body, true), here: body };
      return { told: { ok: false, ...refusal(language, body.error, body.message, { otherwise: "guest_failed" }) }, may: body.may, blocked: body.error === "guests_blocked", asksAgain: body.asksAgain };
    } catch {
      return { told: { ok: false, ...refusal(language, "guest_failed") } };
    }
  };
  const first = await make();
  if (first.told.ok) {
    if (!window.isSecureContext && !elsewhere && await pressed() && !(await windowBusy())) await showLink(first.told.link, language);
    return first.told;
  }
  if (first.here) {
    await showOnlyHere(language, first.here, shows, await pressed());
    return first.told;
  }
  if (!(first.may || first.blocked)) return first.told;
  if (!(await pressed())) {
    notPressed("guest_link_not_pressed");
    return first.told;
  }
  if (await windowBusy()) return first.told;
  if (elsewhere) {
    if (first.may === "let" || first.may === "ask") elsewhere();
    return first.told;
  }
  const came = await askGuests(app, first, make, session, language);
  if (came === "asked") return { ok: false, ...refusal(language, "guests_asked") };
  return came === "no" ? first.told : came;
}

/** The window itself; answers what came of it: what making the link was answered, once it was let. */
async function askGuests(app: App, { may, asksAgain }: Made, make: () => Promise<Made>, session: Session, language: string): Promise<Told | "asked" | "no"> {
  const text = wordsIn(language, "guests");
  const said = element("p", "", "problem");
  said.setAttribute("role", "alert");
  const acts = element("div", undefined, "acts");
  const leave = element("button", may === "let" || may === "ask" ? text.cancel : text.close);
  leave.type = "button";
  let came: Told | "asked" | "no" = may === "asked" ? "asked" : "no";
  let first: HTMLElement = leave;
  const title = may === "let" ? withApp(text.letTitle, app.name) : may === "ask" ? text.askTitle : may === "asked" || may === "declined" ? withApp(text.waitingTitle, app.name) : text.blockedTitle;
  await openWindow({ asked: true, language, label: title, name: { guests: may ?? "blocked" }, first: () => first, draw: (over) => {
    leave.addEventListener("click", () => over.close());
    const draw = (title: string, lines: string[]) => {
      over.card.setAttribute("aria-label", title);
      over.card.replaceChildren(element("h2", title), ...lines.map((line, index) => element("p", line, index ? "muted" : undefined)), said, acts);
    };
    const answers = (label: string, path: string, done: () => void | Promise<void>) => {
      const button = element("button", label, "first");
      button.type = "button";
      button.dataset.guestsAnswer = may;
      button.addEventListener("click", async () => {
        said.textContent = "";
        button.disabled = leave.disabled = true;
        over.card.setAttribute("aria-busy", "true");
        try {
          const response = await post(`/a/${app.slug}/_/guests/${path}`, session);
          if (!response.ok) throw await refusalOf(response);
          await done();
        } catch (error) {
          const why = error instanceof Refused ? refusal(language, error.code) : undefined;
          said.textContent = !why ? text.unreachable : error instanceof Refused && error.code === "guests_blocked" ? why.message : unsaid(why.error, text.failed);
        } finally {
          over.card.removeAttribute("aria-busy");
          button.disabled = leave.disabled = false;
          if (leave.isConnected) leave.focus();
        }
      });
      return button;
    };
    if (may === "let") {
      acts.append(answers(text.let, "let", async () => {
        const { told } = await make();
        came = told;
        if (!told.ok) return over.close(true);
        first = drawLink(over, told.link, language);
        over.shown();
      }));
      draw(title, [withApp(text.letBody, app.name), ...asksAgainSaid(text, asksAgain, language), text.letBack]);
    } else if (may === "ask") {
      acts.append(answers(text.ask, "ask", () => {
        came = "asked";
        leave.textContent = text.close;
        acts.replaceChildren(leave);
        draw(withApp(text.waitingTitle, app.name), [text.asked]);
      }));
      draw(title, [withApp(text.askBody, app.name), text.askBack]);
    } else if (may === "asked") {
      draw(title, [text.waiting]);
    } else if (may === "declined") {
      draw(title, [wordsIn(language, "needs").declined]);
    } else {
      draw(title, [may === "unblock" ? text.blockedHere : text.blocked]);
    }
    acts.append(leave);
  } });
  return came;
}
