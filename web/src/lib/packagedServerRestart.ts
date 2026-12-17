import { serverOnThisComputer } from "./deviceFolder";

/**
 * Whether this window can start the server it shows again itself: the
 * desktop app's window on the app's own server, which runs inside the app and
 * starts again on the same data when asked. A phone app runs no server, and a
 * window on another server's profile shows one this app doesn't run — the
 * app's own restarter would start the wrong server, or none: that server is
 * asked to start again instead (it has the program it runs in do so), or its
 * person starts it again.
 */
export function canRestartPackagedServer(): boolean {
  return serverOnThisComputer();
}

/** Starts the app's own server again and resolves once it answers again. */
export async function restartPackagedServer(): Promise<void> {
  const { Call } = await import("@wailsio/runtime");
  await Call.ByName("main.ServerRestarter.Restart");
}
