/**
 * Counts told only to whoever shares, as what goes that may surprise them:
 * addresses that stand in the words, what is hidden in a file, files that may
 * name their maker. What was shared isn't made up of them, so nobody who
 * takes it is told of them.
 */
export const tellsApart: ReadonlySet<string> = new Set(["emails", "hiddenSheets", "hiddenSlides", "hiddenWords", "namedFiles"]);
