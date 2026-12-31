// What a person lets an app do is said in more than one of Leafen's screens:
// the window of what the app may do, the drive's Disconnect from Drive, the
// settings' apps working as them. Each page of this browser where the app is
// open hears that it changed there and reads anew what stands
// (platform-web/src/appNow.ts), for the app's screen to be told. What is said
// here is only which app it was, among Leafen's own pages: no app hears it.
const changedEvent = "leafen:app-lets";
const changes = typeof BroadcastChannel === "function" ? new BroadcastChannel(changedEvent) : undefined;

/** Says that what the person lets an app do changed here, by the app's slug or its id with "app:" before it. */
export function appLetsChanged(app: string): void {
  window.dispatchEvent(new CustomEvent(changedEvent, { detail: app }));
  changes?.postMessage(app);
}

/** Runs `changed` as it was said of an app here or in another page of this browser, by any of its `names`. Returns what stops it. */
export function onAppLetsChanged(names: readonly string[], changed: () => void): () => void {
  const said = (app: unknown) => {
    if (typeof app === "string" && names.includes(app)) changed();
  };
  const here = (event: Event) => said((event as CustomEvent<unknown>).detail);
  const elsewhere = (event: MessageEvent) => said(event.data);
  window.addEventListener(changedEvent, here);
  changes?.addEventListener("message", elsewhere);
  return () => {
    window.removeEventListener(changedEvent, here);
    changes?.removeEventListener("message", elsewhere);
  };
}
