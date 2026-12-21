// Offline on this device, kept by the drive's page: whether it is on, which
// files are here, how far keeping them is, and whether the server is away,
// as the drive's and the office's screens read it
// (shared-web/src/offlineMarks.ts). It is turned on for one person in one
// browser, and off it removes all it kept; another person signing in here,
// or an organization that stopped allowing it, removes it too.
import { changedHere, FILES, forget, readList, register, writeList, type KeptList } from "@leafen/shared-web/offlineKept";
import { offlineNow, onAsked, setOffline as set, subscribeOffline, type Progress } from "@leafen/shared-web/offlineMarks";
import { forgetEditors } from "../files/editors";
import { api, onAnswer } from "../api";
import { uploadsLeft } from "../files/uploads";
import { changesHere, sendChanges, type Sent } from "./changes";
import { keepAll } from "./keeping";

export { ask, isAsked, isHere, offlineNow, useOffline, type Offline } from "@leafen/shared-web/offlineMarks";

/** How long after a change, and how often without one, what is here is looked over. */
const SOON_MS = 4000;
const AGAIN_MS = 10 * 60_000;
/** While something made or changed here still waits, though the server answers: someone edits the file now, or it was refused. */
const WAITING_MS = 60_000;
const AWAY_MS = 20_000;

let person = "";
let timer = 0;
let busy = false;
/** Something was asked for, or changed, while what is here was being looked over: it is looked over once more after. */
let again = false;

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
  if (offlineNow().away || navigator.onLine === false || uploadsLeft() > 0) return;
  busy = true;
  const owner = person;
  try {
    // One tab keeps for all of them.
    await navigator.locks.request("leafen-drive-offline", { ifAvailable: true }, async (lock) => {
      const live = () => offlineNow().on && person === owner && navigator.onLine !== false;
      // What was made and changed here goes first: what is kept is brought up to it after.
      set({ waiting: await count() });
      if (lock && offlineNow().waiting) set({ waiting: await sendChanges(owner, (sent) => live() && heardSent(sent)) });
      // The files asked for are the screen's own to say: it hears of one as it is asked.
      const told = (progress: Progress, list: KeptList) =>
        set({ progress: progress.done < progress.of ? progress : null, list: { ...list, asked: offlineNow().list?.asked ?? list.asked } });
      if (lock) await keepAll(owner, live, told);
    });
  } catch {
    // A full disk, or the page going: the next look goes on from what is here.
  } finally {
    busy = false;
    if (offlineNow().on && person === owner) set({ progress: null, list: await readList(), waiting: await count() });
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
  await register().catch(() => undefined);
  set({ waiting: await count() });
  plan(SOON_MS);
}

export async function turnOn(): Promise<void> {
  await register();
  await writeList({ owner: person, files: [], asked: [] });
  // The browser may clear what it keeps when its disk fills, unless asked not to.
  void navigator.storage?.persist?.();
  set({ on: true, list: await readList() });
  forgetEditors();
  plan(0);
}

/** Turns it off and removes everything kept; what the person changed here and didn't send goes only with `changes`, and what anyone else did stays for them. */
export async function turnOff({ changes = false }: { changes?: boolean } = {}): Promise<void> {
  set({ on: false, list: null, progress: null });
  window.clearTimeout(timer);
  await forget({ changesOf: changes ? person : undefined });
}

/** How many files changed here aren't in the drive yet. */
export const unsentHere = async (): Promise<number> => (person ? (await changedHere(person)).length : 0);

// Files asked for, or no longer, here or in another tab of the drive's or the office's: what is here is looked over now.
onAsked(() => plan(0));

window.addEventListener("online", () => (set({ away: false }), lookSoon()));
window.addEventListener("offline", () => set({ away: true }));
