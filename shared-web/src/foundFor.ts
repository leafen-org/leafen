// What a field finds as a name is typed in it comes a moment after the letters, and what was found for the letters
// before stands in its list until then. Enter in that moment took the first of that list: someone else was picked,
// called on or shared with. Of what was found for other words, only what the words typed now still name is offered,
// whoever they name whole first (soNamed.ts).
import { foldedWords, nameForm, soNamedFirst } from "./soNamed";

/** What was found, and the words it was found for. */
export type FoundFor<One> = { words: string; all: One[] };

/** A letter of Hangul begun and not yet a syllable, at the end of what is typed: it names nobody by itself. */
const BEGUN = /[\u3131-\u3163]+$/;

/** What may be picked for the words typed now: all that was found for them, or what of an earlier list still says them (`said`: its names and addresses). Null while that isn't known. */
export function offeredFor<One>(found: FoundFor<One> | null, typed: string, said: (one: One) => (string | undefined)[]): One[] | null {
  const wanted = nameForm(typed);
  if (!found || nameForm(found.words) === wanted) return found && found.all;
  const words = wanted.replace(BEGUN, "");
  const still = found.all.filter((one) => said(one).some((name) => foldedWords(name ?? "").includes(words)));
  return still.length ? soNamedFirst(still, typed, said) : null;
}
