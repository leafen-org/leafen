// What one of Leafen's own apps says when something it asked of Leafen
// failed. The SDK's error (LeafenError) names what in its code; its message
// is English, for agents and logs, and never reaches the person. The screen
// says it in their words — a reason the app knows itself (its worker's
// English reason, read in the app's own words), else the shared words for
// the code, else that it couldn't be done — and what they can do: try again,
// and tell the server's administrator if it keeps happening.

// Its words are Leafen's catalogs', handed over with the app's own
// (screen-words.js).
import { sharedWords } from "./screen-words.js";

/**
 * The person's words for a failure: the app's own for its reason (own, which
 * reads a reason in them, undefined for one it doesn't know), else the shared
 * ones for its code.
 */
export function failureLine(context, error, own = () => undefined) {
  const words = sharedWords(context, "appFailure");
  const text = String(error?.message ?? "");
  const reason = text.includes(": ") ? text.slice(text.indexOf(": ") + 2) : text;
  const code = typeof error?.code === "string" ? error.code : text.split(": ")[0];
  return own(reason) ?? own(text) ?? words.codes?.[code] ?? words.other ?? "";
}

/** What the person can do about a failure, in their words. */
export function failureNext(context) {
  return sharedWords(context, "appFailure").next ?? "";
}

/**
 * The note a screen shows in place of what it couldn't read: what happened,
 * what to do, and a button that tries again (again; none without one).
 */
export function failureNote(context, h, error, again, attributes = {}, own = undefined) {
  const words = sharedWords(context, "appFailure");
  return h("div", { class: "error", role: "alert", ...attributes },
    h("p", {}, failureLine(context, error, own)),
    h("p", {}, failureNext(context)),
    again ? h("button", { class: "secondary", type: "button", on: { click: again } }, words.again ?? "") : null);
}
