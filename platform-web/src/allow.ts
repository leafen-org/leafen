// A person lets an app use the server's services as them, the first time
// they open it, on this page rather than in the app's own screen: what it
// asks for stands here, and nothing of the app runs until they chose. They
// take it back whenever they like in the window of what it may do, which the
// menu of the app's icon on the start screen opens over the app's page
// (shared-web appMayDo.ts), beside its notices and what it does at set times.
import { letGoOfAppData } from "@leafen/shared-web/appDataKept";
import { readAskedWords } from "@leafen/shared-web/askedWords";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { guardWindow } from "@leafen/shared-web/pressGuard";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import type { LocationSaid } from "@leafen/shared-web/appLocation";
import { openWindow } from "./appWindow";
import { askedTitle } from "./askedLine";
import { locationSaid } from "./location";
import { element, ownWords, refusalOf, Refused, unsaid } from "./parts";
import { lets, useLines, type Held } from "./uses";
import { refusalIn, wordsIn } from "./words";
import type { Use } from "./uses";

/** reviewed says Leafen's list of apps reviewed the version installed: one from elsewhere says so as it asks. */
export type Asking = { slug: string; name: string; uses: Use[]; allowed: boolean;
  /** What they let it do now, by what it uses: all of it where allowed, else some or none. */
  held?: Held; notices?: { sends: boolean; on: boolean };
  schedules?: { key: string; name: string; on: boolean }[]; reviewed?: boolean;
  /** What they said of its asking where they are, for an app that may ask (location.ts). */
  location?: { let: LocationSaid } | null;
  /** Where what it sees could go from the server; none from a server older than it. */
  out?: { to: "anyone" | "some" | "none"; places?: string[]; more?: number } };

/** Says, under what an app asks for, where what it sees could go from this server. */
const goesOut = (app: Asking, text: ReturnType<typeof wordsIn<"allow">>) => {
  if (!app.out) return [];
  const { to, places = [], more = 0 } = app.out;
  const line = element("p", places.length ? `${text.outPlaces} ` : { anyone: text.outAnyone, some: text.outSome, none: text.outNone }[to], "muted");
  places.forEach((place, at) => line.append(at ? ", " : "", element("bdi", place)));
  if (more) line.append(` +${more}`);
  line.dataset.appOut = to;
  return [line];
};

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
  app.held = allow ? uses : {};
  if (!allow) letGoOfLeft(app, session);
}

/** What the app's screen left in this browser was read with what the person now took back: it goes at once. */
const letGoOfLeft = (app: Asking, session: Session) => void letGoOfAppData(({ user, slug }) => user === session.user.id && slug === app.slug);

/** Takes back what the person let the app do in another app, the rest kept: it asks for it again as they open it. */
async function cutOff(app: Asking, other: string, session: Session): Promise<void> {
  const response = await fetchSignedIn(`/a/${app.slug}/_/allow?service=${encodeURIComponent(other)}`, { method: "DELETE" }, session);
  if (!response.ok) throw await refusalOf(response);
  app.held = Object.fromEntries(Object.entries(app.held ?? {}).filter(([use]) => !use.startsWith(`${other}/`)));
  app.allowed = asked(app).every((use) => lets(app.held ?? {}, use));
  letGoOfLeft(app, session);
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
export async function askFirst(app: Asking, place: HTMLElement, session: Session, language: string): Promise<boolean> {
  if (asked(app).length === 0 || app.allowed || window.sessionStorage.getItem(laterKey(app))) return false;
  const text = wordsIn(language, "allow");
  const words = await readAskedWords(language);
  return new Promise((chosen) => {
    const card = element("section", undefined, "card asking");
    // Another app's screen may have opened this page at a press meant for itself: the choices wait a moment too.
    const guard = guardWindow({ inside: () => [card], waits: true, stop: () => undefined });
    const opened = (asked: boolean) => { guard.end(); chosen(asked); };
    card.append(askedTitle(text.title, app.name), useLines(asked(app), language, { words }), ...unreviewed(app, text), ...goesOut(app, text),
      element("p", text.note), element("p", text.back, "muted"), choices(text, [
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
  line.append(box, ownWords(element("span", label)));
  return line;
}

/** Whether the app may know where its person is, as a switch: the page that reads it for the app hears of a change at once. */
const locationSwitch = (app: Asking, location: { let: LocationSaid }) => ({
  get on() { return location.let === "yes"; },
  set on(on: boolean) {
    location.let = on ? "yes" : "no";
    locationSaid(app.slug);
  },
});

/**
 * Opens the window of what the app may do as its person, over its page: what
 * it uses, to let or take back, its notices and what it does at set times,
 * each a switch of their own.
 */
export async function showMayDo(app: Asking, session: Session, language: string): Promise<void> {
  const text = wordsIn(language, "allow");
  const words = await readAskedWords(language);
  let close: HTMLElement | null = null;
  void openWindow({ asked: false, language, label: text.button, first: () => close, draw: (over) => {
    const draw = () => {
      const uses = asked(app).length > 0;
      // Some of it let and some not: each line says which.
      const held = app.allowed || asked(app).some((use) => lets(app.held ?? {}, use)) ? app.held : undefined;
      const nothing = !uses && !app.notices?.sends && !app.schedules?.length && !app.location;
      // What stands where the press was is another button now: the second of two quick presses answers none.
      const drawn = () => { draw(); over.shown(); };
      const acts = choices(text, [
        ...(uses && !app.allowed ? [{ label: text.allowOnly, first: true, run: async () => { await tell(app, session, true); drawn(); } }] : []),
        ...(uses && held ? [{ label: text.end, run: async () => { await tell(app, session, false); drawn(); } }] : []),
        { label: text.close, run: () => over.close(true) },
      ]);
      close = [...acts.querySelectorAll("button")].at(-1) ?? null;
      // Another app it works in is cut off at its own line, the rest kept.
      const cut = { label: text.cut, run: (other: string, button: HTMLButtonElement) => {
        button.disabled = true;
        void cutOff(app, other, session).then(drawn, (error: unknown) => {
          button.disabled = false;
          const problem = acts.querySelector(".problem");
          if (problem) problem.textContent = error instanceof Refused ? unsaid(error.code, text.failed) : text.unreachable;
        });
      } };
      over.card.replaceChildren(askedTitle(!uses ? "{app}" : app.allowed ? text.held : text.title, app.name),
        ...(uses ? [useLines(asked(app), language, held ? { held, cut, words } : { words }), ...unreviewed(app, text), ...goesOut(app, text), element("p", text.note)] : []),
        ...(uses && !held ? [element("p", text.ended, "muted")] : []),
        ...(nothing ? [element("p", text.nothing)] : []),
        ...(app.schedules?.length ? [element("strong", text.schedules), ...app.schedules.map((each) => switchLine(each.name, each, (on) => ({ path: "schedules", body: { key: each.key, on } }), app, session))] : []),
        ...(app.location ? [switchLine(text.location, locationSwitch(app, app.location), (on) => ({ path: "location", body: { on } }), app, session)] : []),
        ...(app.notices?.sends ? [switchLine(text.notices, app.notices, (on) => ({ path: "notices", body: { on } }), app, session)] : []), acts);
    };
    draw();
  } });
}
