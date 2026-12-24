import { activeDateLocale, shortTimeFields } from "./i18n";

// What became of an invitation's mail is decided once for every app on the
// server, from what the server is (shared-web/src/serverFacts.ts); the
// documents read it here.
export { inviteMail, type InviteMail } from "./serverFacts";

/** When a mail waiting its turn goes, as its row and notice say it: the time of day, after the day where that isn't today. */
export function inviteMailTime(at: number): { time: string; context?: "onDay" } {
  const locale = activeDateLocale(), date = new Date(at);
  if (date.toDateString() === new Date().toDateString()) return { time: new Intl.DateTimeFormat(locale, shortTimeFields(locale)).format(date) };
  return { time: new Intl.DateTimeFormat(locale, { month: "long", day: "numeric", ...shortTimeFields(locale) }).format(date), context: "onDay" };
}
