// The toolbox's words in the person's language: Leafen's catalogs carry them
// to the app (appScreens, which Leafen hands its own apps as context.words;
// screen-words.js). A word with values reads them in its {{name}} places, a
// counted one in its language's form for the count.
import { sayWord, shapedWords } from "./screen-words.js";

const SHAPE = { functions: { lossDriveUnreadMore: ["names", "count"] }, lists: ["tools"], keys: {} };

/** The screens' plain words, by name (the loss labels and names a bundle carries among them). */
export function strings(context) {
  return shapedWords(context, SHAPE);
}

/** A word with its values, a counted one in its language's form for the count. */
export function say(context, key, values) {
  return sayWord(context?.words?.app ?? {}, context?.locale, key, values);
}

/** What an import holds, a count for each word given ([word, count]), one after another. */
export function countsLine(context, counts) {
  return counts.map(([key, count]) => say(context, key, { count })).join(" · ");
}
