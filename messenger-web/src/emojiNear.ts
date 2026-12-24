// The emoji ":" and a few letters list: those whose name begins with them, the
// shortest first, then those holding them, then those a word for them in the
// screen's language begins with, then those whose name has the letters in their
// order with a little between — and which letters of the name they are, to be
// marked.
import { CATEGORIES, foundBy, localEmojiName, ownEmojis, type Emoji } from "./emoji";

export type Near = { emoji: Emoji; name: string; at: number[] };

// How far apart letters typed may stand in a name: one between each two of a
// short word, where nearly every name would do, up to four of a longer one.
const SHORT = 3;
const between = (typed: string) => (typed.length <= SHORT ? 1 : 4);

// The longest name whose letters may all stand apart: in a longer one they are there by chance.
const APART = 12;

const run = (from: number, length: number) => Array.from({ length }, (_, at) => from + at);

/** Where the letters stand in a name in their order, the closest together; null where they don't. */
function spread(name: string, typed: string): number[] | null {
  const far = between(typed);
  let best: number[] | null = null;
  for (let from = name.indexOf(typed[0]!); from >= 0; from = name.indexOf(typed[0]!, from + 1)) {
    const at = [from];
    for (const letter of typed.slice(1)) {
      const next = name.indexOf(letter, at.at(-1)! + 1);
      if (next < 0 || next - at.at(-1)! - 1 > far) break;
      at.push(next);
    }
    if (at.length === typed.length && (!best || at.at(-1)! - at[0]! < best.at(-1)! - best[0]!)) best = at;
  }
  return best;
}

/** How near a name is: its tier, and in it the greater the nearer — how much of the name was typed, less the further in it begins. */
function nearness(name: string, typed: string): { tier: number; near: number; at: number[] } | null {
  const from = name.indexOf(typed);
  const part = typed.length / name.length;
  if (from === 0) return { tier: 0, near: part, at: run(0, typed.length) };
  if (from > 0) return { tier: 0, near: part * 0.48 * 0.88 ** (from - 1), at: run(from, typed.length) };
  const at = spread(name, typed);
  if (!at) return null;
  // The fewer pieces the letters fall in the nearer, and a piece that begins one of the name's words nearer than one within.
  const pieces = at.filter((one, index) => one !== at[index - 1]! + 1);
  if (pieces.length === typed.length && name.length > APART) return null;
  const begins = pieces.filter((one) => one > 0 && name[one - 1] === "_").length;
  return { tier: 2, near: begins * 0.5 - pieces.length + part * 0.4, at };
}

/** The emoji near what is typed, the nearest first. */
export function nearEmoji(words: string, most: number): Near[] {
  const typed = words.trim().toLowerCase();
  if (!typed) return [];
  const found: (Near & { tier: number; near: number })[] = [];
  for (const emojis of [ownEmojis(), ...CATEGORIES.map((category) => category.emojis)]) {
    for (const emoji of emojis) {
      const here = localEmojiName(emoji.name);
      let best: (typeof found)[number] | null = null;
      for (const name of here ? [...emoji.names, here] : emoji.names) {
        const one = nearness(name, typed);
        if (one && (!best || one.tier < best.tier || (one.tier === best.tier && one.near > best.near))) best = { emoji, name, ...one };
      }
      if ((!best || best.tier > 1) && foundBy(emoji).some((word) => word.startsWith(typed))) best = { emoji, name: here ?? emoji.name, at: [], tier: 1, near: 0 };
      if (best) found.push(best);
    }
  }
  return found.sort((a, b) => a.tier - b.tier || b.near - a.near).slice(0, most).map(({ emoji, name, at }) => ({ emoji, name, at }));
}
