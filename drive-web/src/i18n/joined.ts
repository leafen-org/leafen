// Names and values as the drive's lines join them, by the marks and the words the screens' language has for it.
import { labelled as labelledIn, listed as listedIn, type Told } from "@leafen/shared-web/sentenceGap";
import { language } from ".";

/** Names in a sentence ("Kim, Lee and Park"). */
export const namesTogether = (names: readonly string[]): string => new Intl.ListFormat(language(), { type: "conjunction" }).format(names);
/** Things one after another in a cell or after a colon ("pdf, docx, png"). */
export const listed = (things: Told): string => listedIn(things, language());
/** What something is and its value ("Drive and Office: On"). */
export const labelled = (label: string, value: string): string => labelledIn(label, value, language());
