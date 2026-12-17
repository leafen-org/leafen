// The messenger's language lists, as Slack's (a person's language in the
// preferences, a workspace's in its settings): each language in its own words,
// so a person who chose one they can't read finds theirs again, and in one
// order whatever the screen speaks — by those words, letters read without their
// marks (Čeština among the C's), scripts one after another (Latin first,
// Hangul last).
import { LANGUAGE_OPTIONS, type LanguageOption } from "@leafen/shared-web/languages";

const unmarked = (name: string) => name.normalize("NFD").replace(/\p{M}/gu, "").normalize("NFC");

export const OWN_LANGUAGE_NAMES: readonly LanguageOption[] = LANGUAGE_OPTIONS
  .map((one) => ({ one, key: unmarked(one.label) }))
  .sort((a, b) => (a.key < b.key ? -1 : a.key > b.key ? 1 : 0))
  .map(({ one }) => one);
