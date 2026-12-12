"use client";

const APP_INTERACTIVE_EVENT = "leafen:app-interactive";

/**
 * Signal that user-facing app chrome has rendered and background work may run.
 * `staysHere` marks a page a person stays on — the signed-in app, a public
 * page — rather than one usually left for another address at once, as a
 * sign-in screen is: only such a page starts the offline worker for the first
 * time (lib/serviceWorker.ts).
 */
export function markAppInteractiveForOfflineWarm(staysHere = false) {
  if (typeof window === "undefined") return;
  window.dispatchEvent(new CustomEvent(APP_INTERACTIVE_EVENT, { detail: { staysHere } }));
}

export function onAppInteractiveForOfflineWarm(listener: (staysHere: boolean) => void) {
  const heard = (event: Event) => {
    listener(event instanceof CustomEvent && (event.detail as { staysHere?: unknown } | null)?.staysHere === true);
  };
  window.addEventListener(APP_INTERACTIVE_EVENT, heard);
  return () => window.removeEventListener(APP_INTERACTIVE_EVENT, heard);
}
