import { isDeviceStoreLockWaitExceeded, isDeviceStoreOut } from "./deviceStoreLock";

// The page outbox's store as this tab has it open (nativePageMutationBrowser.ts).

export interface NativePageStoreOpening<Opened> {
  /** The store as opened, opened when first asked for; refused while it can't be had (isDeviceStoreOut). */
  current(): Promise<Opened>;
  /** The store as opened, or null while it can't be had. */
  orOut(): Promise<Opened | null>;
  /** The opening under way or had, or null. */
  had(): Promise<Opened> | null;
  /** Opens the store anew in place of `previous`, unless something else did. */
  reopen(previous: Promise<Opened>): Promise<Opened>;
  /** Runs `work` on the store as opened, and once more on it opened anew when it failed as the store went under it (`lost`). */
  run<T>(work: (opened: Opened) => Promise<T> | T): Promise<T>;
  /**
   * Hands in a change on its way to the server: its place in the line is taken now, as this is called, and `work`
   * is given the store, or null while it can't be had, once every change handed in before it was given it. What `work`
   * does before it first waits — the store asked to keep the change — is done before the next one's. One kept before it
   * is sent (handInKeep) is handed in again under its ID, `change`, and goes by the place it took then.
   */
  handIn<T>(work: (opened: Opened | null, turn: NativeChangeTurn) => Promise<T>, change?: string): Promise<T>;
  /**
   * Hands in the keeping of a change, as handIn: nothing (null) while the store can't be had, and once more on it opened
   * anew, as run. `stands`, it is done once its sending is, for those after it that aren't in the store it is kept in;
   * its sending may then wait for none of them.
   */
  handInKeep<T>(work: (opened: Opened) => Promise<T> | T, change?: string, stands?: boolean): Promise<T | null>;
  /** A change kept so goes another way than handIn, as its page goes: what stands behind it goes on. */
  wentPastLine(change: string): void;
  dispose(): void;
}

/** A change's place among those handed in (handIn), for what it waits for past the store. */
export interface NativeChangeTurn {
  /** It goes past the store, where no lane puts it in order: settles once every change handed in before it is done. */
  past(): Promise<void>;
  /** Settles once those handed in before it that aren't in the store it is in — past it, or in the one before it — are done; null with none. */
  pastAhead(): Promise<void> | null;
}

/**
 * Keeps the opening `open` makes. One that fails is let go, and the store is
 * asked for again next time, `onOut` told what was missed meanwhile; so is
 * one whose store went under it (`lost`). One whose key changed is opened
 * anew at once (`anew`), what listens to the store going on with it. What
 * `first` puts into the store goes in ahead of the next change handed in.
 */
export function createNativePageStoreOpening<Opened>(
  open: (opening: { anew(): void; lost(): void }) => Promise<Opened>,
  onOut: () => void,
  first: (opened: Opened) => Promise<void> | null = () => null,
): NativePageStoreOpening<Opened> {
  let disposed = false;
  let losses = 0;
  let opening: Promise<Opened> | null = null;
  const start = (): Promise<Opened> => {
    const pending: Promise<Opened> = open({
      anew() {
        if (!disposed && opening === pending) opening = start();
      },
      lost() {
        losses += 1;
        if (opening === pending) opening = null;
      },
    });
    void pending.catch(() => {
      if (opening === pending) opening = null;
      onOut();
    });
    return pending;
  };
  const current = () => opening ??= start();
  const orOut = () => current().catch((error: unknown) => {
    if (isDeviceStoreOut(error)) return null;
    throw error;
  });
  const lostUnder = (error: unknown, before: number) => losses !== before && isDeviceStoreOut(error) && !isDeviceStoreLockWaitExceeded(error);
  // The line of the changes handed in. Each takes its place in the task that made it, and the store's opening is
  // waited for inside that place: the next one's begins only once it was given the store, so no step a path waits for
  // on its way there lets a later change by. An order left to how many steps each path waits broke as one path took one
  // more: a letter typed in a cell and taken back with ⌘Z went after the value it was taken back to, and stood over it.
  //
  // The store's lane sends the changes one store keeps in the order kept. One in another store — the one before it
  // was lost — or past the store isn't in that lane: those after it wait till it is done, sent if it was kept to be
  // (`stands`), as they would in the lane.
  type Place = { in: Opened | null; done: Promise<unknown> };
  const handed: Place[] = [];
  let line: Promise<unknown> = Promise.resolve();
  // The place each change took as it was handed in to be kept, till it is sent: its sender may hand it in again long
  // after, behind an older save's answer, with others handed in since. What was done to a row it makes is among them,
  // and waits for the row: sent from the end of the line, the change waited for them, and neither went.
  type Kept = { before: Promise<unknown>; ahead: readonly Place[]; went(): void };
  const keptFor = new Map<string, Kept>();
  const wentPastLine = (change: string) => {
    keptFor.get(change)?.went();
    keptFor.delete(change);
  };
  const take = <T>(work: (opened: Opened | null, turn: NativeChangeTurn) => Promise<T>, own: Pick<Kept, "before" | "ahead">,
    sent?: Promise<void>): { given: Promise<unknown>; going: Promise<T> } => {
    const asked = orOut(), { before, ahead } = own;
    void asked.catch(() => undefined);
    const allDone = (places: readonly Place[]) => Promise.all(places.map(({ done }) => done)).then(() => undefined);
    const turn: NativeChangeTurn = {
      past() {
        place.in = null;
        return allDone(ahead);
      },
      pastAhead() {
        const elsewhere = ahead.filter((other) => other.in !== place.in && handed.includes(other));
        return elsewhere.length ? allDone(elsewhere) : null;
      },
    };
    const given = before.then(async () => {
      const opened = await asked;
      place.in = opened;
      if (opened) {
        await turn.pastAhead();
        await first(opened)?.catch(() => undefined);
      }
      return { going: work(opened, turn) };
    });
    const begun = given.catch(() => undefined), last = line;
    line = last === before ? begun : Promise.all([last, begun]);
    const going = given.then((went) => went.going);
    const place: Place = { in: null, done: going.catch(() => undefined).then(() => sent).then(() => { handed.splice(handed.indexOf(place), 1); }) };
    handed.push(place);
    return { given: begun, going };
  };
  const lineNow = () => ({ before: line, ahead: [...handed] });
  const handIn: NativePageStoreOpening<Opened>["handIn"] = (work, change) => {
    const kept = change === undefined ? undefined : keptFor.get(change);
    const { going } = take(work, kept ?? lineNow());
    return kept && change !== undefined ? going.finally(() => wentPastLine(change)) : going;
  };
  return {
    current,
    orOut,
    had: () => opening,
    reopen(previous) {
      if (!disposed && opening === previous) opening = start();
      return opening ?? previous;
    },
    async run(work) {
      const before = losses;
      const opened = await current();
      try {
        return await work(opened);
      } catch (error) {
        if (!lostUnder(error, before)) throw error;
        return work(await current());
      }
    },
    handIn,
    wentPastLine,
    handInKeep<T>(work: (opened: Opened) => Promise<T> | T, change?: string, stands = false) {
      const before = losses, own = lineNow();
      let went: () => void = () => undefined;
      const sent = new Promise<void>((resolve) => { went = resolve; });
      if (change !== undefined && keptFor.has(change)) stands = false;
      const { given, going } = take<T | null>(async (opened, turn) => {
        if (!opened) return null;
        try {
          return await work(opened);
        } catch (error) {
          if (!lostUnder(error, before)) throw error;
          await turn.past();
          return work(await current());
        }
      }, own, stands ? sent : undefined);
      if (change !== undefined && !keptFor.has(change)) keptFor.set(change, { before: given, ahead: own.ahead, went });
      return going;
    },
    dispose() {
      disposed = true;
    },
  };
}
