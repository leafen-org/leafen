// The screen's words in the person's language: a file each under words/, as
// Leafen's own screens have them, English where there is none.

async function read(language) {
  return (await import(`./words/${language}.js`)).default;
}

/** The words of a language, those that take a number as functions of it. */
export async function wordsIn(language) {
  // English stands in for a language there is no file for, and for a word one lacks.
  let words = await read("en");
  for (const each of new Set([language, language.split("-")[0]])) {
    try { words = { ...words, ...(await read(each)) }; break; } catch { /* the next */ }
  }
  const counted = (name) => (count) => {
    let form = "other";
    try { form = new Intl.PluralRules(language).select(count); } catch { /* the other form */ }
    return (words[`${name}_${form}`] ?? words[`${name}_other`]).replace("{{count}}", String(count));
  };
  return { ...words, undated: counted("undated"), more: counted("more"),
    hourLabel: (hour, padded) => words.hourLabel.replace("{{hour}}", String(hour)).replace("{{padded}}", padded) };
}
