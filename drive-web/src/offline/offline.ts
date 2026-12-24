// Offline on this device, kept by the drive's page: whether it is on, which
// files are here, how far keeping them is, and whether the server is away,
// as the drive's and the office's screens read it
// (shared-web/src/offlineMarks.ts). It is turned on for one person in one
// browser, and off it removes all it kept; another person signing in here,
// or an organization that stopped allowing it, removes it too.
import { changedHere, FILES, forget, forgetChanges, readList, register, writeList, type KeptList } from "@leafen/shared-web/offlineKept";
import { nowHere, offlineNow, onAsked, setOffline as set, subscribeOffline, type Progress } from "@leafen/shared-web/offlineMarks";
import { keepAll, turnToKeep } from "@leafen/shared-web/offlineKeeping";
import { within } from "@leafen/shared-web/withinTime";
import { forgetEditors } from "../files/editors";
import { api, onAnswer } from "../api";
import { uploadsLeft } from "../files/uploads";
import { changesHere, sendChanges, type Sent } from "./changes";

export { ask, isAsked, isHere, offlineNow, useOffline, type Offline } from "@leafen/shared-web/offlineMarks";

/** How long after a change, and how often without one, what is here is looked over. */
const SOON_MS = 4000;
const AGAIN_MS = 10 * 60_000;
/** How long a person waits for this browser to say what is here, or to turn its worker on or off: one that never answers fails the switch. */
const ANSWERS_MS = 10_000;
/** And signing out, where the sign-out itself asks again and takes what is left (web/src/lib/accountDeviceCopies.ts). */
const LEAVES_MS = 2_000;
/** While something made or changed here still waits, though the server answers: someone edits the file now, or it was refused. */
const WAITING_MS = 60_000;
const AWAY_MS = 20_000;

let person = "";
let timer = 0;
let busy = false;
/** Something was asked for, or changed, while what is here was being looked over: it is looked over once more after. */
let again = false;
/** Files were asked for by name meanwhile: the round under way ends, and the next begins with them. */
let asked = false;

subscribeOffline(() => document.documentElement.toggleAttribute("data-away", offlineNow().on && offlineNow().away));

// Each answer of the drive's says it: the worker marks what it had kept, so the server is away.
onAnswer((response) => {
  // The sign-in ended: the worker lets go of what is kept, and this page keeps nothing more.
  if (response.status === 401) {
    person = "";
    window.clearTimeout(timer);
    return;
  }
  const away = response.headers.has("X-Leafen-Kept");
  if (away === offlineNow().away || (!away && navigator.onLine === false)) return;
  set({ away });
  if (offlineNow().on) plan(away ? AWAY_MS : SOON_MS);
  if (offlineNow().on && away) void count().then((waiting) => set({ waiting }));
});

/** Told of each file sent that was made or changed here. */
let heardSent: (sent: Sent) => void = () => undefined;
export const onSent = (listener: (sent: Sent) => void): void => void (heardSent = listener);

const count = () => changesHere().then((changes) => changes.length, () => offlineNow().waiting);

function plan(after: number): void {
  window.clearTimeout(timer);
  timer = window.setTimeout(() => void look(), after);
}

async function look(): Promise<void> {
  if (!offlineNow().on || !person) return;
  // Without the server it is asked now and then, until it answers (onAnswer).
  if (offlineNow().away && navigator.onLine !== false) await api.about().catch(() => undefined);
  plan(offlineNow().away ? AWAY_MS : AGAIN_MS);
  if (busy) return void (again = true);
  if (offlineNow().away || navigator.onLine === false) return set({ waiting: await count() });
  if (uploadsLeft() > 0) return;
  busy = true;
  asked = false;
  const owner = person;
  let full = false;
  try {
    // One tab keeps for all of them; where a page of the office's has the turn, for a file asked for there, this one's comes soon after.
    await navigator.locks.request(turnToKeep, { ifAvailable: true }, async (lock) => {
      if (!lock) plan(SOON_MS);
      const live = () => offlineNow().on && person === owner && navigator.onLine !== false;
      // What was made and changed here goes first: what is kept is brought up to it after.
      set({ waiting: await count() });
      if (lock && offlineNow().waiting) set({ waiting: await sendChanges(owner, (sent) => live() && heardSent(sent)) });
      const told = (progress: Progress, list: KeptList) => nowHere(list, progress.done < progress.of ? progress : null);
      if (!lock) return;
      full = !(await keepAll(owner, () => live() && !asked, told, { recent: true, atRest: () => live() && !asked && !again && !uploadsLeft() }));
      // What the drive asks as it starts, in its own words: the page that turned offline on had asked it before there was a worker.
      if (live() && !asked) await Promise.allSettled([api.about(), api.settings()]);
    });
  } catch (error) {
    // A full disk, which the settings say, or the page going: the next look goes on from what is here.
    full = (error as { name?: string } | null)?.name === "QuotaExceededError";
  } finally {
    busy = false;
    if (offlineNow().on && person === owner) set({ full, progress: null, list: await readList(), waiting: await count() });
    if (offlineNow().waiting && !offlineNow().away) plan(WAITING_MS);
    if (again) plan(0);
    again = false;
  }
}

/** Something changed in the drive: what is here is looked over a little after. */
export function lookSoon(): void {
  if (offlineNow().on) plan(SOON_MS);
}

/** Says whose page this is and whether the organization allows it; nobody's, or someone else's, leaves nothing here. */
export async function startOffline(userId: string, allowed: boolean): Promise<void> {
  if (!offlineNow().possible) return;
  let list = await readList();
  if (list && (list.owner !== userId || !allowed)) {
    await forget();
    set({ on: false, list: null, progress: null });
    list = null;
  }
  person = userId;
  if (!list) {
    // What a worker on its way out kept after all goes the next time.
    if ((await caches.keys()).some((name) => name.startsWith("leafen-drive-offline-") && name !== FILES)) await forget();
    // What they changed here before they were signed out still has to get to the drive: it is on again until they turn it off.
    if (userId && allowed && (await changedHere(userId)).length) return turnOn();
    return set({ on: false, list: null });
  }
  set({ on: true, list });
  await inTime(register()).catch(() => undefined);
  set({ waiting: await count() });
  plan(SOON_MS);
}

const inTime = <T>(work: Promise<T>) => within(work, ANSWERS_MS, "This browser didn't answer in time.");

export async function turnOn(): Promise<void> {
  await inTime(register());
  await writeList({ owner: person, files: [], asked: [] });
  // The browser may clear what it keeps when its disk fills, unless asked not to.
  void navigator.storage?.persist?.();
  set({ on: true, list: await readList() });
  forgetEditors();
  plan(0);
}

/** Turns it off and removes everything kept; what the person changed here and didn't send goes only with `changes`, and what anyone else did stays for them. */
export async function turnOff({ changes = false }: { changes?: boolean } = {}): Promise<void> {
  set({ on: false, list: null, progress: null, full: false });
  window.clearTimeout(timer);
  await inTime(forget({ changesOf: changes ? person : undefined }));
}

/** How many files changed here aren't in the drive yet. */
export const unsentHere = async (): Promise<number> => (person ? (await inTime(changedHere(person))).length : 0);

/** The same, for whoever signs out: none where this browser doesn't say, as the sign-out itself asks then. */
export const unsentLeaving = (): Promise<number> => within(unsentHere(), LEAVES_MS, "What was changed offline couldn't be read in time.").catch(() => 0);

/** Lets go of what the person changed here and didn't send, once they said so signing out; the sign-out takes the rest. */
export const letGoLeaving = (): Promise<void> => within(forgetChanges(person), LEAVES_MS, "What was changed offline didn't go in time.").catch(() => undefined);

// Files asked for, or no longer, here or in another tab of the drive's or the office's: what is here is looked over now.
onAsked(() => ((asked = true), plan(0)));

window.addEventListener("online", () => (set({ away: false }), lookSoon()));
window.addEventListener("offline", () => set({ away: true }));
