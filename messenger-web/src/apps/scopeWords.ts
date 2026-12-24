// What a scope lets an app do and what an event tells it, in the reader's words,
// without whose it is: the windows they stand in say that already.
import type { Word, Words } from "../words";

/** What each of the events the templates hear is. */
const EVENT_ABOUT: Record<string, Word> = {
  app_home_opened: "appEventAbout_app_home_opened", app_mention: "appEventAbout_app_mention", "message.channels": "appEventAbout_message.channels",
  "message.groups": "appEventAbout_message.groups", "message.im": "appEventAbout_message.im",
};

/** An event's words, "" for one that has none. */
export const eventSaid = (t: Words, event: string) => (EVENT_ABOUT[event] ? t(EVENT_ABOUT[event]) : "");

/** A scope's words, its bot's or a person's, "" for one that has none. */
export function scopeSaid(t: Words, side: "bot" | "user", scope: string, app: string): string {
  if (scope === "incoming-webhook") return t("appHooks");
  const said = t(`${side === "bot" ? "scopeBot_" : "scopeYou_"}${scope}` as Word, { bot: app || "app", app: app || "app" });
  // Whose action it is ends the line in brackets, in each language's own words.
  return said.startsWith("scope") ? "" : said.replace(/\s*[(（][^()（）]+[)）]$/u, "");
}
