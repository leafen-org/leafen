// The room this browser has for what is kept to open without the server. It
// may have less than all of it — a disk nearly full, a browser that gives a
// site little —, and then as much as fits is kept, the rest left out: a set
// that wouldn't fit isn't fetched, and one the browser refuses midway goes
// again, whole, so that what is after it has its place.

/** Left free of what the browser says there is, for the list of what is here and the screens' answers. */
const SPARE = 256 << 10;
/** How long what a browser refused for want of room isn't fetched again, where it said there was enough. */
const REFUSED_MS = 60 * 60_000;

/** The least a set weighed that the browser refused though it said it had the room for it, and when. */
let refused: { bytes: number; at: number } | null = null;

export type Room = ReturnType<typeof roomHere>;

/** The room as one turn of keeping finds it. */
export function roomHere() {
  let short = false;
  return {
    /** Whether anything was left out for want of room. */
    short: () => short,
    /** Whether so many bytes more fit, by what the browser says; true where it doesn't say. */
    async fits(bytes: number): Promise<boolean> {
      const { quota, usage = 0 } = (await navigator.storage?.estimate?.().catch(() => undefined)) ?? {};
      const fits = (quota === undefined || quota - usage > bytes + SPARE) && !(refused && bytes >= refused.bytes && Date.now() - refused.at < REFUSED_MS);
      if (!fits) short = true;
      return fits;
    },
    /** Keeps an answer, of a set that weighs so much in all: false where the browser has no room for it. */
    async put(cache: Cache, key: string, answer: Response, bytes: number): Promise<boolean> {
      try {
        await cache.put(key, answer);
        return true;
      } catch (error) {
        if ((error as { name?: string } | null)?.name !== "QuotaExceededError") throw error;
        short = true;
        refused = { bytes, at: Date.now() };
        return false;
      }
    },
  };
}
