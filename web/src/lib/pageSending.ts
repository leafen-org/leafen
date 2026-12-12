import { hasDesktopMenuBar } from "./desktopMenuCommands";

// While this device keeps changes the server doesn't have yet — in the store,
// or written down by a tab gone for one open to take — the page says so to
// the Mac app, which keeps all its pages going at a shown page's pace though
// no window shows them until no page holds any, and lets WebKit slow them
// again then (desktop/page_sending_desktop.go): any open page may be the one
// that sends them. Hidden or behind other apps' windows, the app's pages
// were slowed so that the 30,000 lines a tab closed while the server was
// away left reached it minutes after it answered again, where the app in
// front sent them in about half a minute (2026-12-07). A browser's tab and
// the Windows app's page aren't held: the page says nothing there.

const holding = new Set<symbol>();
let told = false;
let telling: Promise<void> = Promise.resolve();

function tell(sending: boolean) {
  telling = telling.then(async () => {
    const { Call } = await import("@wailsio/runtime");
    await Call.ByName("main.PageSending.Hold", sending);
  }).catch(() => undefined);
}

/** A hold of the page of its own: told true while it keeps something to send, false once not. */
export function pageSendingHold(): (holds: boolean) => void {
  const reason = Symbol("sending");
  return (holds) => {
    if (holds) holding.add(reason);
    else holding.delete(reason);
    const now = holding.size > 0;
    if (now === told) return;
    told = now;
    if (hasDesktopMenuBar()) tell(now);
  };
}

/**
 * Holds the page going while the store keeps any change: read again as this
 * tab's changes start or end and as another tab's change the store. Returns
 * the stop, which lets go.
 */
export function holdWhileStoreKeeps(store: {
  readPendingCount(): Promise<number>;
  subscribeChanges(listener: () => void): () => void;
  subscribePending(listener: (pendingCount: number) => void): () => void;
}): () => void {
  // Nothing to hold elsewhere, so the store isn't read for it either.
  if (!hasDesktopMenuBar()) return () => undefined;
  const hold = pageSendingHold();
  let stopped = false;
  let reading = false;
  let again = false;
  const read = () => {
    if (stopped) return;
    if (reading) { again = true; return; }
    reading = true;
    void store.readPendingCount().then((count) => { if (!stopped) hold(count > 0); }, () => undefined).finally(() => {
      reading = false;
      if (again) { again = false; read(); }
    });
  };
  const stopPending = store.subscribePending((count) => {
    // A change just begun holds at once; its end is read from the store, which may keep others.
    if (count > 0) hold(true);
    read();
  });
  const stopChanges = store.subscribeChanges(read);
  read();
  return () => {
    stopped = true;
    stopPending();
    stopChanges();
    hold(false);
  };
}
