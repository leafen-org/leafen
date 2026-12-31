import { SUBMIT_ASK } from "@/lib/startScreenAsk";

/** The link the start screen was opened to ask for the reviewed list with, by its ID, from a service that hasn't the window for it. */
export function submitAsked(): string {
  if (typeof window === "undefined" || !window.location.hash.startsWith(SUBMIT_ASK)) return "";
  const id = window.location.hash.slice(SUBMIT_ASK.length);
  return /^[\w-]{1,64}$/u.test(id) ? id : "";
}

/** Takes it out of the address once its window is closed, so a reload doesn't ask again. */
export function forgetSubmitAsked() {
  if (window.location.hash.startsWith(SUBMIT_ASK)) window.history.replaceState(window.history.state, "", window.location.pathname + window.location.search);
}
