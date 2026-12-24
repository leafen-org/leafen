// What the bundles say, one file a language (words/<language>.json): the
// messenger's own writing for their canvases, lists and workflows, read only
// when the window opens. English is the source; a language without its file,
// or a word its file lacks, reads English.
import en from "./words/en.json";

export type BundleWords = {
  name: string;
  about: string;
  canvases: Record<string, { title: string; body: string }>;
  // views: the names of the views a list opens on (bundles.ts Opens).
  lists: Record<string, { title: string; about: string; columns: Record<string, string>; items: Record<string, string>[]; views?: Record<string, string> }>;
  flows: Record<string, { title: string; about: string; form?: string; message?: string }>;
  // What the ready note says of each of its canvases and lists, {link} where its name goes.
  ready?: Record<string, string>;
};
export type TemplateWords = {
  choices: Record<string, string>;
  flows: { notice: string; won: string; welcome: string; join: string; form: string };
  // What the ready note says of a workflow, by what it does.
  ready?: Record<string, string>;
  bundles: Record<string, BundleWords>;
};

const english = en as TemplateWords;
const others = import.meta.glob<TemplateWords>(["./words/*.json", "!./words/en.json"], { import: "default" });

// A language's words over English's, part by part.
function over(base: TemplateWords, given: Partial<TemplateWords>): TemplateWords {
  const bundles: Record<string, BundleWords> = {};
  for (const [key, one] of Object.entries(base.bundles)) {
    const own = given.bundles?.[key];
    bundles[key] = own
      ? { ...one, ...own, canvases: { ...one.canvases, ...own.canvases }, lists: { ...one.lists, ...own.lists }, flows: { ...one.flows, ...own.flows }, ready: { ...one.ready, ...own.ready } }
      : one;
  }
  return { choices: { ...base.choices, ...given.choices }, flows: { ...base.flows, ...given.flows }, ready: { ...base.ready, ...given.ready }, bundles };
}

/** The bundles' words in a language, its base's, else English. */
export async function templateWords(language: string): Promise<TemplateWords> {
  const read = others[`./words/${language}.json`] ?? others[`./words/${language.split("-")[0]}.json`];
  const given = read ? await read().catch(() => null) : null;
  return given ? over(english, given) : english;
}
