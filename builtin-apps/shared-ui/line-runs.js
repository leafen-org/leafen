// The words of a line, or of several, as a converter reads them: runs with
// their formatting and, where each stood among them, the pictures and files a
// block's words can't hold. What a line shows comes right after that line:
// put after all the lines read together, a picture stood under the last of
// them as though it were that one's.

/** Words that are one thing, whatever they hold: an equation, a mention. */
const isWhole = (marks) => Boolean(marks?.equation || marks?.mention);

const trimmed = (runs) => {
  if (runs.length) {
    runs[0].insert = runs[0].insert.replace(/^\s+/u, "");
    runs[runs.length - 1].insert = runs[runs.length - 1].insert.replace(/\s+$/u, "");
  }
  return runs.filter((run) => run.insert.length > 0);
};

export class LineRuns {
  /** `losses` is what the converter counts what it leaves out in, to say it of the line it was on. */
  constructor(losses = null) {
    this.items = [];
    this.losses = losses;
    this.told = losses?.waiting.length ?? 0;
  }

  add(insert, attributes) {
    if (!insert) return;
    this.hear();
    const last = this.items.at(-1);
    if (last?.insert !== undefined && JSON.stringify(last.attributes ?? {}) === JSON.stringify(attributes ?? {})) last.insert += insert;
    else this.items.push(attributes && Object.keys(attributes).length ? { insert, attributes } : { insert });
  }

  /** A picture or a file, however the converter names one. */
  show(shown) {
    this.hear();
    this.items.push({ shown });
  }

  // The losses counted since the last words were on the line they are on.
  hear() {
    const waiting = this.losses?.waiting ?? [];
    if (waiting.length > this.told) this.items.push({ places: waiting.slice(this.told) });
    this.told = waiting.length;
  }

  /** The words alone, as one text. */
  runs() {
    const words = new LineRuns();
    for (const item of this.items) words.add(item.insert, item.attributes);
    return trimmed(words.items);
  }

  /** All it shows, in order. */
  shown() {
    return this.items.filter((item) => item.shown !== undefined).map((item) => item.shown);
  }

  /** `{ runs, shown, places }` up to and with each line that shows something, then what is left. */
  parts() {
    this.hear();
    const parts = [];
    let words = new LineRuns();
    let part = { shown: [], places: [] };
    const end = () => {
      const runs = words.runs();
      if (runs.length || part.shown.length) parts.push({ runs, ...part });
      words = new LineRuns();
      part = { shown: [], places: [] };
    };
    for (const { insert, attributes, shown, places } of this.items) {
      if (shown !== undefined) part.shown.push(shown);
      else if (places) part.places.push(...places);
      else {
        const at = part.shown.length && !isWhole(attributes) ? insert.indexOf("\n") : -1;
        words.add(at < 0 ? insert : insert.slice(0, at), attributes);
        if (at < 0) continue;
        end();
        words.add(insert.slice(at + 1), attributes);
      }
    }
    end();
    return parts;
  }

  /**
   * For a block whose first words are its own (a list's item, a quote): its
   * `runs`, what they show, and the parts that stand in it after. A picture
   * above its first words stands under them.
   */
  held() {
    const parts = this.parts();
    const at = Math.max(parts.findIndex((part) => part.runs.length), 0);
    return { runs: parts[at]?.runs ?? [], shown: parts.slice(0, at + 1).flatMap((part) => part.shown), rest: parts.slice(at + 1) };
  }
}

/**
 * Writes lines as paragraphs, what each shows right after it: `paragraph(runs)`
 * makes one and answers its id, `show(shown)` what it shows.
 */
export async function writeLines(parts, losses, paragraph, show) {
  for (const { runs, shown, places } of parts) {
    if (runs.length) losses.moved(places, paragraph(runs));
    await show(shown);
  }
}
