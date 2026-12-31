// A person lets an app use the server's services as them, the first time
// they open it, on this page rather than in the app's own screen: what it
// asks for stands here, and nothing of the app runs until they chose. It asks
// again the same way where the app may send what it sees further since than
// they were told (internal/platform/out_consent.go), and says so first. They
// take it back whenever they like in the window of what it may do, which the
// menu of the app's icon on the start screen opens over the app's page
// (shared-web appMayDo.ts), beside its notices and what it does at set times.
import { letGoOfAppData } from "@leafen/shared-web/appDataKept";
import { readAskedWords } from "@leafen/shared-web/askedWords";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { guardWindow } from "@leafen/shared-web/pressGuard";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import type { LocationSaid } from "@leafen/shared-web/appLocation";
import { letsChanged } from "./appNow";
import { openWindow } from "./appWindow";
import { hooksSection } from "./hooks";
import { askedTitle } from "./askedLine";
import { locationSaid } from "./location";
import { element, ownWords, refusalOf, Refused, unsaid } from "./parts";
import { lets, useLines, type Held } from "./uses";
import { refusalIn, wordsIn } from "./words";
import type { Use } from "./uses";

/** reviewed says Leafen's list of apps reviewed the version installed: one from elsewhere says so as it asks. */
export type Asking = { slug: string; name: string; id?: string; version?: string; uses: Use[]; allowed: boolean;
  /** What they let it do now, by what it uses: all of it where allowed, else some or none. */
  held?: Held; notices?: { sends: boolean; on: boolean };
  schedules?: { key: string; name: string; on: boolean }[]; reviewed?: boolean;
  /** What they said of its asking where they are, for an app that may ask (location.ts). */
  location?: { let: LocationSaid } | null;
  /** Whether it sends to webhooks its people give it (hooks.ts). */
  webhooks?: boolean;
  /** Where what it sees could go from the server; none from a server older than it. */
  out?: { to: "anyone" | "some" | "none"; places?: string[]; more?: number; emails?: string[];
    /** The services it changes things in, whose places people opened to those outside show what it writes there. */
    stands?: string[] };
  /** That is further than they were told as they let it: it does nothing as them until they let it again. */
  outgrown?: boolean };

/** Says, under what an app asks for, where what it sees could go from this server. */
const goesOut = (app: Asking, text: ReturnType<typeof wordsIn<"allow">>) => {
  if (!app.out) return [];
  const { to, places = [], more = 0, emails = [], stands = [] } = app.out;
  const line = element("p", places.length ? `${text.outPlaces} ` : { anyone: text.outAnyone, some: text.outSome, none: text.outNone }[to], app.outgrown ? undefined : "muted");
  places.forEach((place, at) => line.append(at ? ", " : "", element("bdi", place)));
  if (more) line.append(` +${more}`);
  line.dataset.appOut = to;
  const lines = [line];
  if (emails.length) {
    // People's email addresses, which the app has Leafen send there and never sees; "" is a place the administrator set.
    const addresses = element("p", `${text.outEmails} `, app.outgrown ? undefined : "muted");
    emails.forEach((place, at) => addresses.append(at ? ", " : "", place ? element("bdi", place) : text.outEmailsSet));
    addresses.dataset.appOutEmails = "";
    lines.push(addresses);
  }
  const open = stands.map((service) => ({ pages: text.standsPages, drive: text.standsDrive, messenger: text.standsMessenger })[service]).filter((place) => place !== undefined);
  if (open.length) {
    const beside = element("p", text.standsOpen.replace("{places}", open.join(", ")), "muted");
    beside.dataset.appOutStands = stands.join(" ");
    lines.push(beside);
  }
  return lines;
};

/** What an app asks for, and where what it sees could go: that first, and that it is new, where it is why they are asked again. */
const asksFor = (app: Asking, uses: HTMLElement, text: ReturnType<typeof wordsIn<"allow">>) => {
  if (!app.outgrown) return [uses, ...unreviewed(app, text), ...goesOut(app, text)];
  const grown = element("p", text.outgrown);
  grown.dataset.appOutgrown = "";
  return [grown, ...goesOut(app, text), uses, ...unreviewed(app, text)];
};

/** Says, under what an app asks for, that Leafen's list didn't review it. */
const unreviewed = (app: Asking, text: ReturnType<typeof wordsIn<"allow">>) => app.reviewed === false ? [element("p", text.unreviewed, "unreviewed")] : [];

/** What an app asks a person for: what it uses of the services this server has. */
const asked = (app: Asking) => app.uses.filter((use) => use.here);

async function tell(app: Asking, session: Session, allow: boolean): Promise<void> {
  const uses = Object.fromEntries(asked(app).map((use) => [use.service, use.may]));
  const response = await fetchSignedIn(`/a/${app.slug}/_/allow`, allow
    ? { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ uses, out: app.out }) }
    : { method: "DELETE" }, session);
  if (!response.ok) throw await refusalOf(response);
  app.allowed = allow;
  app.held = allow ? uses : {};
  app.outgrown = false;
  letsChanged(app);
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
  letsChanged(app);
  letGoOfLeft(app, session);
}

const laterKey = (app: Asking) => `leafen-app-later:${app.slug}:${asked(app).map((use) => `${use.service}=${use.may}`).join(",")}${app.outgrown ? `:${JSON.stringify(app.out)}` : ""}`;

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

/** Whether the person chose, in this tab, to open the app without letting it what it asks. */
export const openedWithout = (app: Asking): boolean => window.sessionStorage.getItem(laterKey(app)) !== null;

/** What stands over the choices as an app asks. */
const askedLines = (app: Asking, language: string, words: Awaited<ReturnType<typeof readAskedWords>>, text: ReturnType<typeof wordsIn<"allow">>) =>
  [askedTitle(text.title, app.name), ...asksFor(app, useLines(asked(app), language, { words }), text), element("p", text.note), element("p", text.back, "muted")];

/** Asks the person, where they haven't said yet, before the app opens; answers whether it asked. */
export async function askFirst(app: Asking, place: HTMLElement, session: Session, language: string): Promise<boolean> {
  if (asked(app).length === 0 || app.allowed || openedWithout(app)) return false;
  const text = wordsIn(language, "allow");
  const words = await readAskedWords(language);
  return new Promise((chosen) => {
    const card = element("section", undefined, "card asking");
    // Another app's screen may have opened this page at a press meant for itself: the choices wait a moment too.
    const guard = guardWindow({ inside: () => [card], waits: true, stop: () => undefined });
    const opened = (asked: boolean) => { guard.end(); chosen(asked); };
    card.append(...askedLines(app, language, words, text), choices(text, [
      { label: text.allow, first: true, run: async () => { await tell(app, session, true); opened(true); } },
      { label: text.without, run: () => { window.sessionStorage.setItem(laterKey(app), "1"); opened(true); } },
    ]));
    place.replaceChildren(card);
  });
}

/**
 * Asks someone with an account who is in the app as a guest is (main.ts), as
 * they pressed in it to go on as themselves: over its screen, which stands as
 * they left it where they don't let it. Answers whether they did.
 */
export async function askAsThemselves(app: Asking, session: Session, language: string): Promise<boolean> {
  const text = wordsIn(language, "allow");
  const words = await readAskedWords(language);
  let close: HTMLElement | null = null;
  await openWindow({ asked: true, language, label: text.button, name: { appAsking: "" }, first: () => close, draw: (over) => {
    const acts = choices(text, [
      { label: text.allow, first: true, run: async () => { await tell(app, session, true); over.close(true); } },
      { label: text.close, run: () => over.close(true) },
    ]);
    close = [...acts.querySelectorAll("button")].at(-1) ?? null;
    over.card.append(...askedLines(app, language, words, text), acts);
  } });
  return app.allowed;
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
      .then((response) => {
        if (!response.ok) {
          box.checked = !on;
          return;
        }
        state.on = on;
        letsChanged(app);
      }, () => { box.checked = !on; })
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
  const [words, hooks] = await Promise.all([readAskedWords(language), app.webhooks ? hooksSection(app.slug, session, language) : []]);
  let close: HTMLElement | null = null;
  void openWindow({ asked: false, language, label: text.button, first: () => close, draw: (over) => {
    const draw = () => {
      const uses = asked(app).length > 0;
      // Some of it let and some not: each line says which.
      const held = app.allowed || asked(app).some((use) => lets(app.held ?? {}, use)) ? app.held : undefined;
      const nothing = !uses && !app.notices?.sends && !app.schedules?.length && !app.location && !app.webhooks;
      // What stands where the press was is another button now: the second of two quick presses answers none.
      const drawn = () => { draw(); over.shown(); };
      const acts = choices(text, [
        ...(uses && !app.allowed ? [{ label: text.allowOnly, first: true, run: async () => { await tell(app, session, true); drawn(); } }] : []),
        ...(uses && (held || app.outgrown) ? [{ label: text.end, run: async () => { await tell(app, session, false); drawn(); } }] : []),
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
        ...(uses ? [...asksFor(app, useLines(asked(app), language, held ? { held, cut, words } : { words }), text), element("p", text.note)] : []),
        ...(uses && !held && !app.outgrown ? [element("p", text.ended, "muted")] : []),
        ...(nothing ? [element("p", text.nothing)] : []),
        ...(app.schedules?.length ? [element("strong", text.schedules), ...app.schedules.map((each) => switchLine(each.name, each, (on) => ({ path: "schedules", body: { key: each.key, on } }), app, session))] : []),
        ...hooks,
        ...(app.location ? [switchLine(text.location, locationSwitch(app, app.location), (on) => ({ path: "location", body: { on } }), app, session)] : []),
        ...(app.notices?.sends ? [switchLine(text.notices, app.notices, (on) => ({ path: "notices", body: { on } }), app, session)] : []), acts);
    };
    draw();
  } });
}
