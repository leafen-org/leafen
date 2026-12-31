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
import { element, ownWords, Refused, refusalOf, unsaid } from "./parts";
import { asksAgainSaid, withNames, wordsIn } from "./words";

type Explained = { part: string; name?: string; why: string; may?: "let" | "give" | "manage" | "ask" | "asked" | "declined"; at?: string; wide?: boolean; sends?: string;
  wants?: Want[]; managers?: boolean; yours?: string[]; elsewhere?: boolean;
  /** How many people turning it on asks again. */
  asksAgain?: number };
/** One thing the server's administrator hasn't given the app for a part (internal/platform/doors_given.go). */
type Want = { kind: "address" | "addresses" | "secret" | "account" | "login" | "people" | "service" | "endpoint"; key?: string; name?: string; help?: string; type?: "url"; defaultPort?: number;
  /** The short address an endpoint is opened with, as its app wishes. */
  short?: string;
  /** Whether other websites may show its images too, once it is open. */
  images?: boolean;
  /** Whether its pages show other websites inside them. */
  frames?: boolean };
type Why = "not_here" | "not_declared" | "not_approved" | "not_set" | "other_server" | "by_upload" | "location_declined" | "guests" | "link_room" | "embedded" | "works" | "other";

const whys = new Set(["not_here", "not_declared", "not_approved", "not_set", "other_server", "by_upload", "location_declined", "guests", "link_room", "embedded"]);
const whyOf = (told: string): Why => (told === "" ? "works" : whys.has(told) ? (told as Why) : "other");

/** What a person's screen is told of beside the manifest's parts (context.can), by the part it goes by. */
const alongside: Record<string, string> = { rooms: "realtime", invite: "guests" };

/**
 * A part's name as people read it, by its name in the manifest; one there are
 * no words for is a feature. What has someone in with no account is told them
 * as what they do there themselves.
 */
export function partName(language: string, part: string, forGuest: boolean): string {
  const parts = wordsIn(language, "parts") as Record<string, string>;
  const theirs = wordsIn(language, "partsForGuests") as Record<string, string>;
  return (forGuest && (theirs[part] ?? (part.startsWith("guests.") ? theirs.guests : undefined))) || (parts[part] ?? parts.other!);
}

/**
 * What the window says once it knows: the lines, the first of them why, what its person can do of it, and the fields it is typed in; works, of a part
 * that does; and what the app calls the part, where it has a name for it.
 */
type Said = { lines: string[]; act?: HTMLElement; form?: HTMLFormElement; works?: boolean; name?: string };
/** What the app's screen was told of its parts (context.can). */
export type Can = Record<string, boolean>;
type Busy = (button: HTMLButtonElement, work: () => Promise<void>) => void;
type Over = { close: () => void; draw: (said: Said) => void; busy: Busy };
type App = { slug: string; name: string };

/**
 * Says why a part of the app doesn't work, in a window, and is done as it
 * closes; an administrator who opened the part there, or gave what it waited
 * for, has the app drawn anew (`letHere`). Only for a press in the app a moment ago, and with no other
 * window standing: without the press it answers not_pressed. The window shows at the
 * press; why comes as the server says it. `can` is what the screen was told as it opened.
 */
export async function explainPart(app: App, asked: unknown, session: Session, language: string, letHere: () => void, can: Can, inPage = false): Promise<void | "not_pressed"> {
  const now = await asksNow(asked);
  if (typeof now !== "object") return now;
  await explainHere(app, now.part, session, language, letHere, can, inPage);
}

/**
 * The same at a press on this page itself (shutBand.ts), or once the app's was found to be one.
 * `enough` says when what was done there is all of it, where what is still missing is asked for in another window right after.
 */
export async function explainHere(app: App, asked: string, session: Session, language: string, letHere: () => void, can: Can, inPage = false,
  enough: (why: string) => boolean = (why) => why === ""): Promise<void> {
  const part = alongside[asked] ?? asked;
  const text = wordsIn(language, "explain"), needs = wordsIn(language, "needs");
  let came = false;
  const tell = async (over: Over): Promise<Said> => {
    const response = await fetchSignedIn(`/a/${app.slug}/_/explain?part=${encodeURIComponent(part)}`, {}, session);
    if (!response.ok) throw await refusalOf(response);
    const told = (await response.json()) as Explained;
    if (came && enough(told.why)) over.close();
    return { ...(await sayOf(told, over)), name: told.name };
  };
  const sayOf = async (told: Explained, over: Over): Promise<Said> => {
    const wants = told.wants ?? [];
    const why = whyOf(told.why);
    const send = async (path: string, body: object) => {
      const answered = await fetchSignedIn(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }, session);
      if (!answered.ok) throw await refusalOf(answered);
    };
    const press = (label: string, work: () => Promise<void>) => {
      const button = element("button", label, "first");
      button.type = "button";
      button.addEventListener("click", () => over.busy(button, work));
      return button;
    };
    // What is left after one thing is given, or the part opened, is told in the same window; with nothing left it closes.
    const given = async () => {
      came = true;
      over.draw(await tell(over));
    };
    // What the server lets, the page itself may still not have: the browser's no, say, or a place in a page.
    const shut = part === locationPart && (why === "works" || why === "location_declined") ? inPage ? "place" as const : why === "works" && await locationShut() : "";
    if (shut) return { lines: [text[`location_${shut}`]] };
    const yours = told.yours?.length ? [withNames(text.yours, { names: listed(told.yours, language) })] : [];
    // Turned on since the screen opened, the app goes on dimming it and has no way to connect an account in: it is opened anew first.
    const toldNot = can[asked] === false && part !== locationPart;
    if (why === "works" && yours.length && !toldNot) return { lines: yours };
    if (why === "works") {
      const works = worksNow(language, toldNot);
      return { ...works, lines: [...works.lines, ...yours] };
    }
    const said: Said = { lines: [why === "by_upload" ? byUpload(language, can.files) : withNames(text[why], { app: app.name })] };
    // What it waits for by name, but for what the window's own fields and button say.
    const named = wants.filter((want) => want.name && !["people", "service", "endpoint"].includes(want.kind) && !(told.may === "give" && want.kind === "address"));
    const endpoints = wants.filter((want) => want.kind === "endpoint");
    for (const off of wants.filter((want) => want.kind === "service")) said.lines.push(withNames(text.serviceOff, { service: partName(language, `uses.${off.key}`, false) }));
    if (named.length) said.lines.push(withNames(text.wants, { names: listed(named.map((want) => want.name!), language) }));
    // One of several is said by its name: what the window is about is then all of the app's endpoints.
    if (endpoints.length && !told.name) said.lines.push(withNames(text.endpointsShut, { names: listed(endpoints.map((want) => want.name ?? want.key!), language) }));
    if (told.managers) said.lines.push(text.byManagers);
    if (told.may === "let") {
      if (told.wide) said.lines.push(withNames(text.wide, { app: app.name }));
      if (told.sends) said.lines.push(told.sends);
      said.lines.push(...asksAgainSaid(text, told.asksAgain, language));
      said.act = press(text.open, async () => {
        await send("/a/_platform/api/admin/doors", { app: `app:${app.slug}`, door: part, open: true });
        await given();
      });
    } else if (told.may === "give" && endpoints.length) {
      const next = endpoints[0]!;
      said.lines.push(withNames(text.endpoint, { app: app.name, name: next.name ?? next.key! }));
      if (next.images) said.lines.push(text.endpointImages);
      if (next.frames) said.lines.push(text.endpointFrames);
      if (next.short) said.lines.push(withNames(text.endpointShort, { address: `/${next.short}` }));
      said.act = press(text.endpointOpen, async () => {
        await send("/a/_platform/api/admin/endpoints", { app: `app:${app.slug}`, endpoint: next.key, open: true, short: next.short });
        await given();
      });
    } else if (told.may === "give") {
      // One thing at a time: its addresses, then the word that lets people.
      const addresses = wants.filter((want) => want.kind === "address");
      if (addresses.length) {
        const { form, inputs } = addressFields(addresses, language);
        said.form = form;
        said.lines.push(told.elsewhere ? text.addressNoteElsewhere : text.addressNote);
        const save = press(text.save, async () => {
          const typed = inputs.filter(({ input }) => input.value.trim());
          if (!typed.length) return inputs[0]!.input.focus();
          for (const { want, input } of typed) await send("/a/_platform/api/admin/setting", { app: `app:${app.slug}`, key: want.key, value: input.value.trim() });
          await given();
        });
        form.addEventListener("submit", (event) => {
          event.preventDefault();
          save.click();
        });
        said.act = save;
      } else {
        said.lines.push(withNames(text.people, { app: app.name }));
        said.act = press(text.open, async () => {
          await send("/a/_platform/api/admin/credentials", { app: `app:${app.slug}`, enabled: true });
          await given();
        });
      }
    } else if (told.may === "manage") {
      // What it waits for may be a setting of the server's, elsewhere than on the app's own page there, or for whoever manages the app to give.
      const at = told.at ?? `/server/apps?part=installed&app=${encodeURIComponent(app.slug)}`;
      said.act = element("button", at === "/server/email" ? text.openMail : at.startsWith("/a/") ? text.openManage : needs.manage, "first");
      said.act.addEventListener("click", () => window.location.assign(serverPath(at)));
    } else if (told.may === "ask") {
      said.act = press(needs.ask, async () => {
        await send(`/a/${app.slug}/_/doors/ask`, { door: part });
        over.draw({ lines: [needs.asked], name: told.name });
      });
      said.lines.push(needs.askBack);
    } else if (told.may === "asked") {
      said.lines.push(needs.waiting);
    } else if (told.may === "declined") {
      said.lines.push(needs.declined);
    }
    return said;
  };
  await sayWhy(part, language, false, tell);
  if (came) letHere();
}

/** The names of a few things, as the language lists them. */
const listed = (names: string[], language: string) => new Intl.ListFormat(language, { type: "conjunction" }).format(names);

/** The fields the addresses an app waits for are typed in, one each, named and explained in its maker's words. */
function addressFields(addresses: Want[], language: string): { form: HTMLFormElement; inputs: { want: Want; input: HTMLInputElement }[] } {
  const text = wordsIn(language, "explain");
  const form = element("form", undefined, "fields");
  const inputs = addresses.map((want) => {
    const label = element("label"), input = element("input");
    input.type = "text";
    input.name = want.key ?? "";
    input.autocomplete = "off";
    input.spellcheck = false;
    input.dir = "ltr";
    input.placeholder = want.type === "url" ? "https://git.example.com/" : withNames(text.addressHost, { port: String(want.defaultPort ?? "") });
    label.append(ownWords(element("span", want.name ?? want.key)), input);
    if (want.help) label.append(ownWords(element("span", want.help)));
    return { want, input, label };
  });
  form.append(...inputs.map((each) => each.label));
  return { form, inputs };
}

/** What is said of a part that works: to press again, or, where the screen was told it doesn't as it opened, to open the app anew. */
function worksNow(language: string, toldNot: boolean): Said {
  const text = wordsIn(language, "explain");
  if (!toldNot) return { lines: [text.works], works: true };
  const act = element("button", text.reopen, "first");
  act.type = "button";
  act.addEventListener("click", () => window.location.reload());
  return { lines: [text.works_anew], act, works: true };
}

/** Why no app has the camera or the microphone, and how a picture gets in all the same, in one that takes files of theirs. */
const byUpload = (language: string, takes: boolean | undefined) => wordsIn(language, "explain")[takes ? "by_upload" : "no_camera"];

/**
 * The same for someone with no account, who hears nothing of the server or who
 * runs it: whether it works, is for people with an account, or is closed now
 * (internal/platform/guest_explain.go). `read` asks the server by their visit,
 * and `declined` whether they said no to the location in it.
 */
export async function explainToGuest(app: App, asked: unknown, language: string, can: Can, read: (part: string) => Promise<Response>, declined: () => boolean): Promise<void | "not_pressed"> {
  const now = await asksNow(asked);
  if (typeof now !== "object") return now;
  const { part } = now;
  const text = wordsIn(language, "explain");
  await sayWhy(part, language, true, async () => {
    const response = await read(part);
    if (!response.ok) throw await refusalOf(response);
    const why = whyOf(((await response.json()) as Explained).why);
    if (why === "by_upload") return { lines: [byUpload(language, can["guests.files"])] };
    if (why !== "works") return { lines: [withNames(text[why], { app: app.name })] };
    if (part !== locationPart) return worksNow(language, can[part] === false);
    const shut = declined() ? "declined_visit" as const : await locationShut();
    return shut ? { lines: [text[`location_${shut}`]] } : worksNow(language, false);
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
  const needs = wordsIn(language, "needs"), text = wordsIn(language, "explain");
  const called = partName(language, part, forGuest), titled = (name: string) => withNames(text.title, { part: name });
  const problem = element("p", "", "problem");
  problem.setAttribute("role", "alert");
  const acts = element("div", undefined, "acts");
  const leave = element("button", needs.close);
  leave.type = "button";
  const failed = (error: unknown) => {
    problem.textContent = !(error instanceof Refused) ? needs.unreachable
      : error.code === "setting_invalid" || error.code === "setting_url_invalid" ? text[error.code]
      : error.code === "guest_session_over" ? wordsIn(language, "refusals").guest_session_over : unsaid(error.code, needs.failed);
  };
  let typedIn: HTMLInputElement | null | undefined;
  await openWindow({ asked: true, language, label: titled(called), name: { explains: part }, first: () => typedIn ?? leave, draw: (shown) => {
    leave.addEventListener("click", () => shown.close());
    const draw = ({ lines, act, form, works, name = called }: Said) => {
      typedIn = form?.querySelector("input");
      acts.replaceChildren(...(act ? [act] : []), leave);
      const heading = works ? name : titled(name);
      shown.card.setAttribute("aria-label", heading);
      shown.card.replaceChildren(element("h2", heading), ...lines.map((line, index) => element("p", line, index ? "muted" : undefined)), ...(form ? [form] : []), problem, acts);
    };
    const busy: Busy = (button, work) => {
      problem.textContent = "";
      button.disabled = leave.disabled = true;
      shown.card.setAttribute("aria-busy", "true");
      void work().catch(failed).finally(() => {
        shown.card.removeAttribute("aria-busy");
        button.disabled = leave.disabled = false;
        const next = typedIn ?? leave;
        if (next.isConnected) next.focus();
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
