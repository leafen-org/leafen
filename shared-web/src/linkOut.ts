// Where an address a file or a page someone else wrote links to may be followed: to the web, or as a letter, and nowhere
// else — a script, a file on a disk, an address with no site. The one place it is judged, for what the office reads and
// edits (office-web mayDraw.ts) and for what the pages' preview draws in its frame (frameLinks.ts).
import { openTabNow } from "./tabAhead";

/** The rule as a pattern's own words, for a frame that shows as links only what is followed. */
export const LEADS_OUT = "^\\s*(?:https?:|mailto:)";
const out = new RegExp(LEADS_OUT, "iu");

/** How an address may be followed: to the web, or as a letter; null for one that may not be. */
export const leadsOut = (to: string): "web" | "mail" | null => (!out.test(to) ? null : /^\s*mailto:/iu.test(to) ? "mail" : "web");

/** Follows an address as a press of its link would, in a tab of its own that is told nothing of this one: why it didn't open, or null once it has. */
export const followOut = (to: string): "nowhere" | "blocked" | null => (!leadsOut(to) ? "nowhere" : openTabNow(to.trim()) ? null : "blocked");
