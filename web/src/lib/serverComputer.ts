import { addressReach } from "./addressReach";
import { serverOnThisComputer } from "./deviceFolder";
import { isPhoneApp } from "./packagedOrigins";
import { serverOrigin } from "./serverOrigin";

/**
 * Whether the person reads this on the computer the server runs on: the
 * desktop app's own server, or a server this device opens at this
 * computer's own address (127.0.0.1, localhost — a browser beside it, the
 * app signed in to a Leafen run apart on it). A phone never is, nor a
 * device that opens the server at its network's or the internet's address.
 */
export function onServerComputer(): boolean {
  if (isPhoneApp()) return false;
  return serverOnThisComputer() || addressReach(serverOrigin()) === "loopback";
}

/**
 * The words' form for what they say of the server's computer — its folders,
 * its ports, its being on and awake: "this computer" only to someone on it,
 * "the computer Leafen runs on" to anyone else (a phone or another computer
 * read "this computer" for the server's). Passed to t() as its context: a
 * key's `_away` form is the one read elsewhere, and a language without it
 * yet shows the key's own words.
 */
export function serverComputerContext(): "away" | undefined {
  return onServerComputer() ? undefined : "away";
}
