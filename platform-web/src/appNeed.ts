// What an app's action needed of another app and wasn't given, for want of
// the server's administrator (internal/platform/app_asks.go): the page says
// why, in a window over the app's screen (appWindow.ts), and has the person ask —
// an administrator lets it there, or goes to where they can. Each is said
// once in the tab: the app may ask again and again as it draws.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { openWindow, windowBusy } from "./appWindow";
import { element, Refused, refusalOf, unsaid } from "./parts";
import { asksAgainSaid, withNames, wordsIn } from "./words";

/** The other app by its id and name, what the app was to do there, what it says it uses it for, why it didn't, and what the person may do of it. */
export type Need = { app: string; name: string; action?: string; for?: string; why: string; may?: "let" | "manage" | "ask" | "asked" | "declined";
  /** How many people letting it asks again. */
  asksAgain?: number };

const reasons = ["not_approved", "app_not_installed", "not_given", "app_paused", "not_opened"] as const;
type Reason = (typeof reasons)[number];
const isReason = (why: string): why is Reason => (reasons as readonly string[]).includes(why);

const saidKey = (slug: string, need: Need) => `leafen-app-need:${slug}:${need.app}:${need.why}`;

/**
 * Says the first of what an action needed that this tab hasn't said yet, once
 * no other window stands and none was closed unanswered a moment ago;
 * `letHere` is done once an administrator lets it here.
 */
export async function sayNeed(app: { slug: string; name: string }, needs: Need[], session: Session, language: string, letHere: () => void): Promise<void> {
  const need = needs.find((each) => isReason(each.why) && each.may && !window.sessionStorage.getItem(saidKey(app.slug, each)));
  if (!need || !isReason(need.why) || await windowBusy()) return;
  const text = wordsIn(language, "needs");
  const said = (line: string) => withNames(line, { app: app.name, other: need.name, action: need.action ?? "" });
  const why = [text[need.why], ...(need.for ? [need.for] : []), ...(need.action ? [text.what] : [])];
  const problem = element("p", "", "problem");
  problem.setAttribute("role", "alert");
  const acts = element("div", undefined, "acts");
  const leave = element("button", text.close);
  leave.type = "button";
  let came = false, answered = false;
  void openWindow({ asked: true, language, label: said(text.title), name: { need: need.why }, first: () => leave, draw: (over) => {
    window.sessionStorage.setItem(saidKey(app.slug, need), "1");
    leave.addEventListener("click", () => over.close(answered));
    const draw = (lines: string[]) => {
      over.card.replaceChildren(element("h2", said(text.title)), ...lines.map((line, index) => element("p", said(line), index ? "muted" : undefined)), problem, acts);
    };
    const press = (label: string, path: string, done: () => void) => {
      const button = element("button", label, "first");
      button.type = "button";
      button.dataset.needAnswer = path;
      button.addEventListener("click", async () => {
        problem.textContent = "";
        button.disabled = leave.disabled = true;
        over.card.setAttribute("aria-busy", "true");
        try {
          const response = await fetchSignedIn(`/a/${app.slug}/_/apps/${path}`, {
            method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: need.app }),
          }, session);
          if (!response.ok) throw await refusalOf(response);
          done();
        } catch (error) {
          problem.textContent = error instanceof Refused ? unsaid(error.code, text.failed) : text.unreachable;
        } finally {
          over.card.removeAttribute("aria-busy");
          button.disabled = leave.disabled = false;
          if (leave.isConnected) leave.focus();
        }
      });
      return button;
    };
    if (need.may === "let") {
      acts.append(press(text.let, "let", () => { came = true; over.close(true); }));
      draw([...why, text.letBody, ...asksAgainSaid(text, need.asksAgain, language)]);
    } else if (need.may === "manage") {
      const manage = element("button", text.manage, "first");
      manage.type = "button";
      manage.addEventListener("click", () => window.location.assign(serverPath(`/server/apps?part=installed&app=${encodeURIComponent(app.slug)}`)));
      acts.append(manage);
      draw(why);
    } else if (need.may === "ask") {
      acts.append(press(text.ask, "ask", () => {
        answered = true;
        acts.replaceChildren(leave);
        draw([text.asked]);
        over.shown();
      }));
      draw([...why, text.askBack]);
    } else {
      draw([...why, need.may === "declined" ? text.declined : text.waiting]);
    }
    acts.append(leave);
  } }).then(() => { if (came) letHere(); });
}
