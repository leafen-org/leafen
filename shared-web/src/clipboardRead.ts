// Reading the clipboard as a press of a screen's own Paste does. The first
// time, the browser asks the person whether the page may read it, in a window
// of its own: the page is without the keys until that window has gone, and a
// browser reads the clipboard for no page without them. So the very paste
// they pressed, and then allowed, came to nothing — in Edge and the Windows
// app's window —, and pasted only as they pressed it again. One allowed so is
// read once more as the page has the keys back.

/** How long the keys may take to come back to the page once the browser's question has gone. */
const keysBackMs = 3_000;

/** Reads the clipboard by `read`; a refusal by one the person allowed meanwhile is read once more. Call it from the press itself. */
export async function readClipboard<T>(read: () => Promise<T>): Promise<T> {
  try {
    // The first, with nothing awaited before it: Safari reads only as the press comes.
    return await read();
  } catch (refused) {
    if (!(await mayRead()) || !(await keysBack())) throw refused;
    return read();
  }
}

/** Whether the person let the page read it; no where the browser doesn't say, as Safari and Firefox don't: they ask at each paste. */
async function mayRead(): Promise<boolean> {
  try {
    return (await navigator.permissions.query({ name: "clipboard-read" as PermissionName })).state === "granted";
  } catch {
    return false;
  }
}

/** Waits for the page to have the keys: whether it has them in time. */
function keysBack(): Promise<boolean> {
  if (document.hasFocus()) return Promise.resolve(true);
  return new Promise((done) => {
    const end = () => {
      clearTimeout(late);
      window.removeEventListener("focus", end, true);
      done(document.hasFocus());
    };
    const late = setTimeout(end, keysBackMs);
    window.addEventListener("focus", end, true);
  });
}
