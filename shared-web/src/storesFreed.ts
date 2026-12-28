// A page left by a link or an address may be kept by the browser as it was, to be shown again at once when the person
// comes back to it, and nothing of it runs meanwhile. In WebKit — Safari, the Mac app, an iPhone's — a transaction of its
// that waited for the page as it was left, one that reads a value and then writes it, keeps its stores to itself all that
// while: the pages opened after it were given their database, and no answer to anything they read or wrote there, for as
// long as the page left was kept. What was typed in them was on the server alone, each save having waited seconds for
// this device; and what was typed the moment before one of them was left was nowhere.
//
// So a page that is left ends what it has under way there. What only writes, and says it is all (`commit`), is written
// all the same. What was ended is done again once the page is shown again (`cutOff`), by whoever asked for it.
const underWay = new Set<IDBTransaction>();
const ended = new WeakSet<IDBTransaction>();
let left = false;

function end(transaction: IDBTransaction): void {
  try {
    transaction.abort();
    ended.add(transaction);
  } catch {
    // All of it is with the browser already, which ends it itself.
  }
}

if (typeof window !== "undefined") {
  window.addEventListener("pagehide", (event) => {
    // One not kept lets go of everything with the page.
    if (!event.persisted) return;
    left = true;
    underWay.forEach(end);
  });
  window.addEventListener("pageshow", () => (left = false), { capture: true });
}

/** Has the page let go of this database's stores as it is left. */
export function freesStores(database: IDBDatabase): IDBDatabase {
  const begin = database.transaction.bind(database);
  database.transaction = (...what) => {
    const transaction = begin(...what);
    underWay.add(transaction);
    const over = () => underWay.delete(transaction);
    transaction.addEventListener("complete", over);
    transaction.addEventListener("abort", over);
    // Begun as the page goes, by what hears it after this does: it has till the end of that to say that it is all.
    if (left) queueMicrotask(() => end(transaction));
    return transaction;
  };
  return database;
}

/**
 * Ends what the page has under way in a database, for what is written there next, as the page is left, to wait behind none
 * of it: what waited for the page would never end, and the browser lets go of all that is in line behind it.
 */
export function endUnderWay(database: IDBDatabase): void {
  for (const transaction of [...underWay]) if (transaction.db === database) end(transaction);
}

/** Whether a transaction that didn't end well was cut off by the page's going, which is there still or again: it is to be done again. */
export const cutOff = (transaction: IDBTransaction | null): boolean => transaction !== null && ended.has(transaction);
