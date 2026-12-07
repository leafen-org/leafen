import * as Y from "yjs";

/**
 * Text the server or another tab sent, put into a page's text as the bytes
 * that came. Taking a change, Yjs writes it out again for the text's
 * "update" listeners (the copy kept here, the room's sender, those that only
 * count changes), and for each line's text new to the page it finds that
 * text's name among all the page's texts, one by one: a 30,000-line page's
 * words taken at once held the page 3.3 s at CPU ×2 in that search alone, as
 * it opened (seen 2026-12-06). Here the listeners hear the bytes that came
 * instead: the same change, which applies the same anywhere, what was here
 * already of it changing nothing. A change that brought nothing new is told
 * to no one, as Yjs does. Inside another change it goes in as Yjs takes it.
 */
export function applyHeardText(document: Y.Doc, update: Uint8Array, origin: unknown) {
  const observers = document._observers;
  if (!observers.has("update") || document._transaction !== null || document._transactionCleanups.length > 0) {
    Y.applyUpdate(document, update, origin);
    return;
  }
  let mine: Y.Transaction | null = null;
  let told = false;
  const began = (transaction: Y.Transaction) => { mine ??= transaction; };
  const cleaned = (transaction: Y.Transaction) => {
    if (transaction !== mine) return;
    if (brought(transaction)) document.emit("update", [update, origin, document, transaction]);
    told = true;
  };
  // Yjs looks for "update" listeners right after a change is cleaned up: for this one, told already, it finds none.
  const has = observers.has;
  observers.has = function hasListeners(this: typeof observers, name: string) {
    if (told && name === "update") {
      told = false;
      return false;
    }
    return has.call(this, name);
  };
  document.on("beforeTransaction", began);
  document.on("afterTransactionCleanup", cleaned);
  try {
    Y.applyUpdate(document, update, origin);
  } finally {
    document.off("beforeTransaction", began);
    document.off("afterTransactionCleanup", cleaned);
    Reflect.deleteProperty(observers, "has");
  }
}

// Whether the change added or removed anything (Yjs's own test before it tells its listeners).
function brought(transaction: Y.Transaction) {
  if (transaction.deleteSet.clients.size > 0) return true;
  for (const [client, clock] of transaction.afterState) {
    if (transaction.beforeState.get(client) !== clock) return true;
  }
  return false;
}
