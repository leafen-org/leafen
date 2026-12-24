// Names and values as the office's lines join them, by the marks and the words the screens' language has for it.
import { labelled as labelledIn, listed as listedIn, noted as notedIn, type Told } from "@leafen/shared-web/sentenceGap";
import { spokenBundle } from "./i18n";

const language = () => spokenBundle() || "en";
/** Things one after another in a cell or after a colon ("B2, C3, D4"). */
export const listed = (things: Told): string => listedIn(things, language());
/** What something is and its value ("Synonyms: quick, fast"). */
export const labelled = (label: string, value: string): string => labelledIn(label, value, language());
/** Words and a note on them in brackets ("Start slideshow (Ctrl+Enter)"). */
export const noted = (words: string, note: string): string => notedIn(words, note, language());
/** A language by its own name ("Français"). */
export const languageName = (language: string): string => new Intl.DisplayNames([language], { type: "language" }).of(language) ?? language;
