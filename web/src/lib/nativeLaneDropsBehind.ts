/**
 * What a step of the lane does with the changes the server answered
 * (nativePageMutationOutbox.ts publishStep): each leaves the store, the
 * step's own target before the step reaches it, the others behind the
 * sending — the next change goes as soon as one is answered, not once the
 * store let that one go. The store's lock is shared with the pages' copies,
 * which a page of tens of thousands of lines holds for seconds at each
 * keep on a thread busy drawing it, and the lane waited for it after every
 * change it sent: a tab reloaded right after 30,000 lines were pasted sent
 * their thirty parts one every four to six seconds, a page copy kept
 * between each two, and the server had them all 50–110 s after the reload
 * (2026-12-07). One not let go stays in the store and is sent again later,
 * which the server answers as taken; whether all went is known as the
 * step ends (`settled`).
 */
export function createLaneDropsBehind<Receipt>(drop: (receipt: Receipt) => Promise<boolean>) {
  const behind: Promise<boolean>[] = [];
  return {
    /** Lets it go: awaited when `now`, saying whether it went; else behind the sending, true for now. */
    async drop(receipt: Receipt, now: boolean): Promise<boolean> {
      const going = drop(receipt);
      if (now) return going;
      behind.push(going);
      return true;
    },
    /** Whether every one let go behind the sending went. */
    async settled(): Promise<boolean> {
      return (await Promise.all(behind)).every(Boolean);
    },
  };
}
