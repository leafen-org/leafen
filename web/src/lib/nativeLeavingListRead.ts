// The changes written down as pages went (nativePageMutationLeaving.ts) are
// one list in localStorage for every tab of the browser, and each tab looks
// at it at each of its turns: whether anything is left, which pages, what to
// take. Read anew each time, a list of 5 million characters (30,000 lines
// pasted and their tab reloaded) held every other tab about 200 ms a look at
// CPU ×4 (2026-12-07). Read again while its text is the same, it is the list
// read last, its records the same objects; what reads it changes none of them.

/** A reader of the list under `key`: empty when there is none or it can't be read. */
export function leavingListReader<Item>(key: string): () => Item[] {
  let last: { text: string; list: Item[] } = { text: "[]", list: [] };
  return () => {
    try {
      const text = localStorage.getItem(key) ?? "[]";
      if (text !== last.text) {
        const value: unknown = JSON.parse(text);
        last = { text, list: Array.isArray(value) ? value as Item[] : [] };
      }
      return last.list;
    } catch {
      return [];
    }
  };
}
