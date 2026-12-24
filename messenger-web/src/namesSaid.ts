// Names as a line of the messenger's says them, in the language it reads in:
// several as a sentence joins them, one with a note beside it in brackets, and
// a length of time in its hours and minutes.
import { labelled as labelledIn, lengthOf as lengthIn, listed as listedIn, noted as notedIn, type Told } from "@leafen/shared-web/sentenceGap";

import { inLine, messengerLanguage } from "./words";

/** Names in a sentence ("Kim, Lee and Park"). */
export const namesTogether = (names: readonly string[]): string => new Intl.ListFormat(messengerLanguage(), { type: "conjunction" }).format(names.map(inLine));
/** One of several, in a sentence ("a message, a reaction or a button"). */
export const eitherOf = (words: readonly string[]): string => new Intl.ListFormat(messengerLanguage(), { type: "disjunction" }).format(words);
/** A name with a note beside it ("Kim (you)"). */
export const noted = (name: string, note: string): string => notedIn(name, note, messengerLanguage());
/** Names one after another, more of them told after ("Kim, Lee and 3 others"). */
export const listed = (names: Told): string => listedIn(names.map((name) => (typeof name === "string" && name ? inLine(name) : name)), messengerLanguage());
/** What something is and what is said of it ("one@example.com: not an email address"). */
export const labelled = (label: string, value: string): string => labelledIn(label, inLine(value), messengerLanguage());
/** One length of time ("1 hour 5 minutes"). */
export const lengthOf = (parts: readonly string[]): string => lengthIn(parts, messengerLanguage());
