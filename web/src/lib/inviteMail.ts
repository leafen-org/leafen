import { activeDateLocale, shortTimeFields } from "./i18n";

// What became of an invitation's mail is decided once for every app on the
// server, from what the server is (shared-web/src/serverFacts.ts); the
// documents read it here.
export { inviteMail, type InviteMail } from "./serverFacts";

/** When a mail waiting its turn goes, as its row and notice say it: the time of day, after the day where that isn't today. */
export function inviteMailTime(at: number): string {
  const locale = activeDateLocale(), date = new Date(at);
  const day = date.toDateString() === new Date().toDateString() ? {} : { month: "long", day: "numeric" } as const;
  return new Intl.DateTimeFormat(locale, { ...day, ...shortTimeFields(locale) }).format(date);
}
