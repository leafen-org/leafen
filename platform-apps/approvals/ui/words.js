// The screen's words in the person's language: a file each under words/, as
// Leafen's own screens have them, English where there is none.

async function read(language) {
  return (await import(`./words/${language}.js`)).default;
}

/** The words of a language, English standing in for what it lacks; say fills a word's {{places}}. */
export async function wordsIn(language) {
  let words = await read("en");
  for (const each of new Set([language, language.split("-")[0]])) {
    try {
      const own = await read(each);
      words = { ...words, ...own, statuses: { ...words.statuses, ...own.statuses }, reasons: { ...words.reasons, ...own.reasons } };
      break;
    } catch { /* the next */ }
  }
  return { ...words, say: (name, values) => words[name].replace(/\{\{(\w+)\}\}/gu, (whole, key) => values[key] ?? whole) };
}
