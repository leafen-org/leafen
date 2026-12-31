import { bringInErrorCodes, type BringIn, type BringInPart, type BringInState, type Contents, type Held, type Need, type Place, type Said } from "@/bringInWire.generated";
import { BRING_IN_ASK } from "@/lib/startScreenAsk";
import { samePart } from "./bringInChanges";

// What the windows of an import by a link go by: what is under way, what may
// be chosen, and how the things that came in off are put together. Nothing
// here is read of the other server's word for what is safe — only what this
// server answered.

/** An import whose server says how far its file is, that a newer Leafen made it and some of it may not come, and why a part didn't. */
export type BringInRead = Omit<BringIn, "parts"> & { file?: { got: number; size: number } | null; partly?: boolean; parts: BringInPartRead[] };
export type BringInPartRead = BringInPart & { failure?: Said };

/** A failure's name, "" for one without. */
export const codeOf = (failure: unknown) => typeof failure === "object" && failure !== null && "code" in failure ? String(failure.code) : "";

/** Whether a read failed because the import isn't this person's, or is gone: it isn't asked for again. */
export const notTheirs = (failure: unknown) => codeOf(failure) === bringInErrorCodes.notFound;

const UNDER_WAY: ReadonlySet<BringInState> = new Set(["reading", "running", "waiting", "undoing"]);

/** The server goes on with it: read again until it stops. */
export const bringInGoesOn = (state: BringInState) => UNDER_WAY.has(state);

/** A part that may be chosen: one this server knows, whether or not what it needs is here yet. */
export const mayTakePart = (part: BringInPart) => part.state === "new" || part.state === "needs";

/** What was chosen in the window: the parts, where each goes, its risky files to come too, and who takes each role. */
export type BringInChoices = {
  chosen: ReadonlySet<number>;
  places: Readonly<Record<number, Place>>;
  taken: Readonly<Record<number, ReadonlySet<string>>>;
  takers: Readonly<Record<string, { id: string; name: string }>>;
};
/** What was chosen, of the parts as they were told then. */
export type BringInChosen = BringInChoices & { of: readonly BringInPart[] };

/**
 * What stands chosen as the window opens: every part that may come in but one
 * Leafen took back, no risky file and nobody for a role. Opened again as what
 * is shared changed, what was chosen stands (`before`), of the same parts and
 * roles and of the very files seen then; what is new starts as it would have.
 */
export function choicesFirst(bringIn: BringInRead, before: BringInChosen | null): BringInChoices {
  const first: { chosen: Set<number>; places: Record<number, Place>; taken: Record<number, ReadonlySet<string>> } = { chosen: new Set(), places: {}, taken: {} };
  for (const part of bringIn.parts) {
    const then = before?.of.find((each) => samePart(each, part));
    if (mayTakePart(part) && (then ? before!.chosen.has(part.n) : !part.reviewed?.revoked)) first.chosen.add(part.n);
    if (!then || !before) continue;
    const place = before.places[part.n];
    if (place) first.places[part.n] = place;
    const files = riskyFilesOf(part.holds).filter((file) => before.taken[part.n]?.has(file.id)
      && riskyFilesOf(then.holds).some((each) => each.id === file.id && each.name === file.name && each.bytes === file.bytes && each.why === file.why));
    if (files.length) first.taken[part.n] = new Set(files.map((file) => file.id));
  }
  const roles = new Set(bringIn.roles.map((role) => role.id));
  return { ...first, takers: Object.fromEntries(Object.entries(before?.takers ?? {}).filter(([role]) => roles.has(role))) };
}

/** Whether Leafen reviewed a part, and hasn't taken that back. */
export const isReviewed = (part: BringInPart) => Boolean(part.reviewed && !part.reviewed.revoked);

/** What a part is called: a reviewed one by the list's own title, never the file's. */
export const partTitle = (part: BringInPart) => part.reviewed && !part.reviewed.revoked ? part.reviewed.title : part.title;

/** What parts held past what their file said of them: what came in off, what came in with the rest, and how many risky files were left out. */
export function unsaidOf(parts: readonly BringInPart[]) {
  const off: BringInPart[] = [], came = new Map<string, number>();
  let risky = 0;
  for (const part of parts) {
    if (!part.unsaid) continue;
    risky += riskyFilesOf(part.unsaid).length;
    for (const { of, n } of part.unsaid.counts ?? []) came.set(of, (came.get(of) ?? 0) + n);
    off.push({ ...part, holds: part.unsaid });
  }
  const shut = shutCounts(off), on = shutCounts(off, true);
  // What runs by itself is told as that, and a file left out isn't one that came: neither is counted twice.
  const less = (of: string, n: number) => {
    const all = came.get(of) ?? 0;
    came.set(of, Math.max(0, all - n));
    return Math.max(0, n - all);
  };
  less("files", risky);
  less("workflows", less("automations", [...shut, ...on].reduce((sum, { what, n }) => sum + (what === "automation" ? n : 0), 0)));
  return { shut, on, came: { counts: [...came].map(([of, n]) => ({ of, n })) } satisfies Contents, risky };
}

/** How many things of these come in off, by what they are; or on, those of the parts Leafen reviewed (`on`). */
export function shutCounts(parts: readonly BringInPart[], on = false): { what: "automation" | "sends" | "frame"; n: number }[] {
  const counts = { automation: 0, sends: 0, frame: 0 };
  for (const part of parts) {
    if (isReviewed(part) !== on) continue;
    const shut = part.holds.shut ?? {};
    for (const what of Object.keys(counts) as (keyof typeof counts)[]) counts[what] += shut[what] ?? 0;
  }
  return (Object.entries(counts) as [keyof typeof counts, number][]).filter(([, n]) => n > 0).map(([what, n]) => ({ what, n }));
}

export const riskyFilesOf = (holds: Contents) => holds.risky ?? [];

/** What a need names: a service or an app. */
export const needKey = (need: Need) => need.service ? `service:${need.service}` : `app:${need.app?.id ?? ""}`;

/** The parts that wait for something, each need once. */
export function needsWaited(parts: readonly BringInPart[]): Need[] {
  const all = new Map<string, Need>();
  for (const part of parts) if (part.state === "waiting" || part.state === "needs") for (const need of part.needs) all.set(needKey(need), need);
  return [...all.values()];
}

/** The things of it that came in, the first of which its window opens. */
export const partsIn = (bringIn: BringIn) => bringIn.parts.filter((part) => part.state === "in");

/** The parts chosen that didn't come, which "try again" asks for alone. */
export const partsFailed = (bringIn: BringInRead) => bringIn.parts.filter((part) => part.state === "left" && part.failure);

/** Whether a part that didn't come may be asked for again: not one of a kind this server doesn't have. */
export const mayComeAgain = (part: BringInPartRead) => part.failure?.code !== "LEAFEN_BRING_IN_UNKNOWN";

/** An address as its reader has to see it: the part that says whose it is, set apart, and the host a browser would really go to where that isn't what stands there. */
export type AddressSeen = { before: string; host: string; after: string; spelled: string };

// Characters that show nothing, or turn the letters after them round: written out, so none hides what an address is.
const UNSEEN = /[\u0000-\u0020\u007f-\u00a0\u00ad\u061c\u200b-\u200f\u2028-\u202e\u2060-\u206f\ufeff]/gu;

export function addressSeen(address: string): AddressSeen {
  const shown = address.replace(UNSEEN, (letter) => encodeURIComponent(letter));
  const mail = /^([^\s/@]+@)([^\s/@]+)$/u.exec(shown);
  const web = mail ? null : /^([a-z][a-z0-9+.-]*:\/\/(?:[^/?#]*@)?)([^/?#]+)(.*)$/iu.exec(shown);
  const [before, host, after] = mail ? [mail[1]!, mail[2]!, ""] : web ? [web[1]!, web[2]!, web[3]!] : ["", shown, ""];
  return { before, host, after, spelled: mail || web ? otherHost(mail ? `https://${host}` : address, host) : "" };
}

/** The host a browser reads out of an address, where it is spelled another way than the one shown; "" where they are one. */
function otherHost(address: string, shown: string): string {
  try {
    const { hostname } = new URL(address);
    return hostname === shown.replace(/:\d*$/u, "").toLowerCase() ? "" : hostname;
  } catch {
    return "";
  }
}

/** The kinds of the window's groups, in their order: what runs by itself, the buttons that send, others' screens, and what waits for an address. */
export const HELD_GROUPS = ["automation", "sends", "frame", "blank"] as const;
export type HeldGroup = typeof HELD_GROUPS[number];

/** Things that go to the same places, on one line: every one of the places, none for what sends nothing outside — or, unsaid, where nobody can say before it runs —, and the things. */
export type HeldBunch = { key: string; places: readonly string[]; unsaid: boolean; things: Held[]; count: number };

/** How many things these lines stand for. */
export const countOf = (things: readonly Held[]) => things.reduce((sum, thing) => sum + Math.max(1, thing.same), 0);

/** Every place a thing goes to, as its line says them: the host a browser goes to, or a mail address whole. */
function placesOf(thing: Held): string[] {
  const places = (thing.to ?? []).map((address) => {
    if (/^[^\s/@]+@[^\s/@]+$/u.test(address)) return address;
    const { host, spelled } = addressSeen(address);
    return spelled || host;
  });
  return [...new Set(places)].sort();
}

/** Whether a line's things send nothing outside, as a number to order by. */
const staysHere = (bunch: HeldBunch) => Number(!bunch.places.length && !bunch.unsaid);

/** The things that came in off, in their groups, those that go to the same places together: the places with the most first, what stays here last. */
export function heldGroups(held: readonly Held[]): { group: HeldGroup; bunches: HeldBunch[]; count: number }[] {
  return HELD_GROUPS.map((group) => {
    const bunches = new Map<string, HeldBunch>();
    for (const thing of held) {
      if (thing.state === "gone" || (thing.state === "blank" ? "blank" : thing.what) !== group) continue;
      const places = group === "blank" ? [] : placesOf(thing), unsaid = !places.length && thing.unsaid === true, key = `${group}:${unsaid ? "?" : places.join(" ")}`;
      const bunch = bunches.get(key) ?? { key, places, unsaid, things: [], count: 0 };
      bunch.things.push(thing);
      bunches.set(key, bunch);
    }
    const all = [...bunches.values()].map((bunch) => ({ ...bunch, count: countOf(bunch.things) }))
      .sort((one, other) => staysHere(one) - staysHere(other) || other.count - one.count);
    return { group, bunches: all, count: all.reduce((sum, bunch) => sum + bunch.count, 0) };
  }).filter(({ bunches }) => bunches.length > 0);
}

/** One that a choice may turn on: off still, and not kept off by the organization or waiting for an address. */
export const mayTurnOn = (thing: Held) => thing.state === "shut";

/** One that was turned on, or came in on. */
export const isOn = (thing: Held) => thing.state === "open";

/** How many of the things that came in are off still, waiting for an address aside. */
export const stillOff = (held: readonly Held[]) => countOf(held.filter(mayTurnOn));

/** The import whose window says what a Leafen file brought in off: it goes by the job's own ID. "" where nothing came in off, as with a file this server made. */
export const broughtInOff = (job: { id: string }): string => "shut" in job && typeof job.shut === "number" && job.shut > 0 ? job.id : "";

/** Whether words are an address someone would import from — a shared link, a shared file's, a published page's —: the search fields that take one offer it. */
export function looksLikeSharedLink(words: string): boolean {
  const text = words.trim();
  return /^https?:\/\/[^/\s]+\/\S+$/iu.test(text)
    && /(?:\/take\/[\w-]{20,}\/?|\.leafenshare|\/pages\/(?:share|site)\/[^/?#]+\/?)(?:[?#]\S*)?$/iu.test(text);
}

/**
 * The address of the page here that pasted words name, "" where it can't be
 * told: the words may be a sentence with the address in it, and may name this
 * server by another address of its own. Only a path of this server's is
 * answered, whatever else the words say.
 */
export function pageHere(words: string): string {
  const named = (words.match(/https?:\/\/[^\s<>"'`]+/giu) ?? []).flatMap((address) => {
    try {
      return [new URL(address.replace(/[.,;:!?)\]}>’”」』]+$/u, ""))];
    } catch {
      return [];
    }
  });
  const here = named.find(({ origin }) => origin === window.location.origin) ?? (named.length === 1 ? named[0] : undefined);
  return here ? `${window.location.origin}${here.pathname}${here.search}${here.hash}` : "";
}

/** The link the start screen was opened with: it runs nothing by being opened, it only stands in the field. */
export function linkAsked(): string {
  if (typeof window === "undefined" || !window.location.hash.startsWith(BRING_IN_ASK)) return "";
  const said = window.location.hash.slice(BRING_IN_ASK.length);
  try {
    return decodeURIComponent(said);
  } catch {
    return said;
  }
}

/** Takes the link out of the address once its window has it or is closed, so a reload doesn't ask again. */
export function forgetLinkAsked() {
  if (window.location.hash.startsWith(BRING_IN_ASK)) window.history.replaceState(window.history.state, "", window.location.pathname + window.location.search);
}
