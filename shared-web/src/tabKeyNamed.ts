// WebKitGTK — the Linux app's window, GNOME Web — names Tab pressed with Shift
// no key at all ("Unidentified"), the key's place alone saying Tab: every
// screen's Shift+Tab, which asks a key named Tab, went by as nothing — a
// window's focus left it, a table's cell didn't move back — and the
// messenger's Ctrl+Shift+Tab went to the app's tabs. So each page gives that
// key its name as the key comes, before anything of the page hears it.

/** Names Tab where the engine named it nothing, for every key a window hears from now on. */
export function nameTabKey(target: Window): void {
  const name = (event: KeyboardEvent) => {
    if (event.key === "Unidentified" && event.code === "Tab") Object.defineProperty(event, "key", { value: "Tab" });
  };
  target.addEventListener("keydown", name, true);
  target.addEventListener("keyup", name, true);
}

if (typeof window !== "undefined") nameTabKey(window);
