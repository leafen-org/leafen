// A person lets an app use the server's services as them, the first time
// they open it, on this page rather than in the app's own screen: what it
// asks for stands here, and nothing of the app runs until they chose. They
// take it back whenever they like in the window of what it may do, which the
// menu of the app's icon on the start screen opens over the app's page
// (shared-web appMayDo.ts), beside its notices and what it does at set times.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { element, refusalOf, Refused, unsaid } from "./parts";
import { useLines } from "./uses";
import { refusalIn, withApp, wordsIn } from "./words";
import type { Use } from "./uses";

/** reviewed says Leafen's list of apps reviewed the version installed: one from elsewhere says so as it asks. */
export type Asking = { slug: string; name: string; uses: Use[]; allowed: boolean; notices?: { sends: boolean; on: boolean };
  schedules?: { key: string; name: string; on: boolean }[]; reviewed?: boolean };

/** Says, under what an app asks for, that Leafen's list didn't review it. */
const unreviewed = (app: Asking, text: ReturnType<typeof wordsIn<"allow">>) => app.reviewed === false ? [element("p", text.unreviewed, "unreviewed")] : [];

/** What an app asks a person for: what it uses of the services this server has. */
const asked = (app: Asking) => app.uses.filter((use) => use.here);

async function tell(app: Asking, session: Session, allow: boolean): Promise<void> {
  const uses = Object.fromEntries(asked(app).map((use) => [use.service, use.may]));
  const response = await fetchSignedIn(`/a/${app.slug}/_/allow`, allow
    ? { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ uses }) }
    : { method: "DELETE" }, session);
  if (!response.ok) throw await refusalOf(response);
  app.allowed = allow;
}

const laterKey = (app: Asking) => `leafen-app-later:${app.slug}:${asked(app).map((use) => `${use.service}=${use.may}`).join(",")}`;

/** The choices under what an app asks for; one that fails says why beside them. */
function choices(text: ReturnType<typeof wordsIn<"allow">>, made: { label: string; run: () => Promise<void> | void; first?: boolean }[]): HTMLElement {
  const acts = element("div", undefined, "acts");
  const problem = element("p", "", "problem");
  problem.setAttribute("role", "alert");
  const buttons = made.map((choice) => {
    const button = element("button", choice.label, choice.first ? "first" : undefined);
    button.type = "button";
    button.addEventListener("click", () => {
      problem.textContent = "";
      for (const each of buttons) each.disabled = true;
      void Promise.resolve().then(choice.run).catch((error: unknown) => {
        problem.textContent = error instanceof Refused ? refusalIn(text, error.code) ?? unsaid(error.code, text.failed) : text.unreachable;
      }).finally(() => { for (const each of buttons) each.disabled = false; });
    });
    return button;
  });
  acts.append(...buttons, problem);
  return acts;
}

/** Asks the person, where they haven't said yet, before the app opens; answers whether it asked. */
export function askFirst(app: Asking, place: HTMLElement, session: Session, language: string): Promise<boolean> {
  if (asked(app).length === 0 || app.allowed || window.sessionStorage.getItem(laterKey(app))) return Promise.resolve(false);
  const text = wordsIn(language, "allow");
  return new Promise((opened) => {
    const card = element("section", undefined, "card asking");
    card.append(element("h2", withApp(text.title, app.name)), useLines(asked(app), language), ...unreviewed(app, text), element("p", text.note), element("p", text.back, "muted"), choices(text, [
      { label: text.allow, first: true, run: async () => { await tell(app, session, true); opened(true); } },
      { label: text.without, run: () => { window.sessionStorage.setItem(laterKey(app), "1"); opened(true); } },
    ]));
    place.replaceChildren(card);
  });
}

/** A switch of the person's own for the app: its notices, or one of what it does at set times. */
function switchLine(label: string, state: { on: boolean }, sent: (on: boolean) => { path: string; body: object }, app: Asking, session: Session): HTMLElement {
  const line = element("label", undefined, "pick");
  const box = element("input");
  box.type = "checkbox";
  box.checked = state.on;
  box.addEventListener("change", () => {
    const on = box.checked;
    const { path, body } = sent(on);
    box.disabled = true;
    void fetchSignedIn(`/a/${app.slug}/_/${path}`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }, session)
      .then((response) => { if (response.ok) state.on = on; else box.checked = !on; }, () => { box.checked = !on; })
      .finally(() => { box.disabled = false; });
  });
  line.append(box, element("span", label));
  return line;
}

/**
 * Opens the window of what the app may do as its person, over its page: what
 * it uses, to let or take back, its notices and what it does at set times,
 * each a switch of their own. Closed, the focus goes back to `back`, else to
 * the page.
 */
export function showMayDo(app: Asking, session: Session, language: string, back?: HTMLElement): void {
  const text = wordsIn(language, "allow");
  // The browser's own dialog: the page under it waits, and Escape closes it.
  const card = element("dialog", undefined, "card window");
  card.setAttribute("aria-label", text.button);
  const draw = () => {
    const uses = asked(app).length > 0;
    const nothing = !uses && !app.notices?.sends && !app.schedules?.length;
    card.replaceChildren(element("h2", !uses ? app.name : app.allowed ? withApp(text.held, app.name) : withApp(text.title, app.name)),
      ...(uses ? [useLines(asked(app), language), ...unreviewed(app, text), element("p", text.note)] : []), ...(uses && !app.allowed ? [element("p", text.ended, "muted")] : []),
      ...(nothing ? [element("p", text.nothing)] : []),
      ...(app.schedules?.length ? [element("strong", text.schedules), ...app.schedules.map((each) => switchLine(each.name, each, (on) => ({ path: "schedules", body: { key: each.key, on } }), app, session))] : []),
      ...(app.notices?.sends ? [switchLine(text.notices, app.notices, (on) => ({ path: "notices", body: { on } }), app, session)] : []), choices(text, [
        ...(uses ? [{ label: app.allowed ? text.end : text.allowOnly, first: !app.allowed, run: async () => { await tell(app, session, !app.allowed); draw(); } }] : []),
        { label: text.close, run: () => card.close() },
      ]));
    card.querySelector("button")?.focus();
  };
  card.addEventListener("close", () => { card.remove(); back?.focus(); });
  document.body.append(card);
  draw();
  card.showModal();
}
