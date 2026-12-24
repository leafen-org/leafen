import type { Session } from "@/types";
import { heldAsSaid } from "../../../shared-web/src/countedWords";
import { languageIntlLocale } from "./i18n";
import { appReadsFromRight } from "./textDirection";

/** Accounts named in one line, each by its email, or its name where it has none. */
export function accountsNamed(sessions: readonly Session[], language: string): string {
  const names = sessions.map(({ user }) => user.email || user.name);
  return new Intl.ListFormat(languageIntlLocale(language), { type: "conjunction" }).format(appReadsFromRight() ? names.map(heldAsSaid) : names);
}
