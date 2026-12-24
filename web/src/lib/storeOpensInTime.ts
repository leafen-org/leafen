import { within } from "../../../shared-web/src/withinTime";
import { diskWaitsFor } from "../../../shared-web/src/writtenHere";

/**
 * An opening of one of the pages' databases, given up past the page's wait
 * for the disk (shared-web writtenHere.ts diskWaitsFor: a few seconds from the
 * page's start, then a moment) as one that failed: a browser at times answers
 * no opening of any at all, and the page, its sidebar drawn, waited for good
 * for what it keeps here before it showed anything of the server's. Given up,
 * the page goes on as with a store that can't be used. A database that comes
 * after all is closed, so it holds up no other tab's.
 */
export function opensInTime(opening: Promise<IDBDatabase>): Promise<IDBDatabase> {
  let givenUp = false;
  opening.then((database) => { if (givenUp) database.close(); }, () => undefined);
  return within(opening, diskWaitsFor(), "This device's store didn't open in time.").catch((error: unknown) => {
    givenUp = true;
    throw error;
  });
}
