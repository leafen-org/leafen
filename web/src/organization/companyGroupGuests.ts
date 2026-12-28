import i18next from "i18next";

import { listed } from "@/lib/sentenceGap";
import type { ListedPerson } from "./ssoEmailListRefusal";

/** The guests said by name; the rest are counted. */
const GUESTS_NAMED = 3;

/** The guests of the server on a company group by name, with what being on it gives a guest and what it doesn't. */
export function groupGuestsSaid(guests: Array<Pick<ListedPerson, "name" | "email">>): string {
  const names = listed(guests.slice(0, GUESTS_NAMED).map((person) => person.name || person.email));
  const more = guests.length - GUESTS_NAMED;
  return i18next.t("workspaceSettingsDialog:serverSSO.groupGuests", {
    count: guests.length,
    names: more > 0 ? i18next.t("workspaceSettingsDialog:serverSSO.groupGuestsMore", { names, count: more }) : names,
  });
}
