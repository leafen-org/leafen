import type { Session } from "@/types";
import { heldSignIn } from "./authSessionStore";
import { dataEpochFor } from "./dataEpoch";
import { socketProtocols } from "../../../shared-web/src/socketSignIn";

// A socket's sign-in goes in a subprotocol, every app's one way
// (shared-web/src/socketSignIn.ts).
export { SOCKET_LOGGED_OUT } from "../../../shared-web/src/socketSignIn";

/** A room connection's sign-in: the history its copy here is from in its address, its token in its subprotocols. */
export function roomSignIn(signIn: Session): { params: Record<string, string>; protocols: string[] } {
  const params: Record<string, string> = {};
  const epoch = dataEpochFor(signIn.user.id);
  if (epoch) params.epoch = epoch;
  return { params, protocols: signInProtocols(signIn) };
}

/** The subprotocols of a socket opened with a sign-in, its token the one held for it as the socket opens. */
export function signInProtocols(signIn: Session): string[] {
  return socketProtocols(() => heldSignIn(signIn)?.token ?? signIn.token);
}
