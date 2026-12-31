// What a tool couldn't carry, for its bundle (docs/bundle.md "losses"): how
// many of each kind, why, and where each was — the page or the row, the block
// that has its place now, and its own name — so that the move's report lists
// them and opens each.

/** What a bundle keeps of them: a kind's places, all places, and a name's letters. */
const KIND_PLACES = 200;
const ALL_PLACES = 800;
const NAME_LETTERS = 100;

const shortName = (name) => {
  const line = String(name ?? "").replace(/\s+/gu, " ").trim();
  const letters = [...line];
  return letters.length > NAME_LETTERS ? `${letters.slice(0, NAME_LETTERS - 1).join("")}…` : line;
};

const NAMES_BEFORE = 3;

/**
 * One kind as a line before the move: what, how many and why; and for the
 * kinds of `named`, which are of the folder's files, the first of their names
 * and how many more, for the person to know which.
 */
export function lossLine({ what, why, count, places = [] }, named = []) {
  const names = named.includes(what) ? [...new Set(places.map((place) => place.name).filter(Boolean))] : [];
  const more = names.length > NAMES_BEFORE ? ` +${names.length - NAMES_BEFORE}` : "";
  return `${what} ${count}${names.length ? ` (${names.slice(0, NAMES_BEFORE).join(", ")}${more})` : ""} — ${why}`;
}

export class Losses {
  /** `first` are losses known before a note is read: `{ what, why, count, names }`, the files a drive couldn't read. */
  constructor(first = []) {
    this.kinds = new Map();
    this.page = {};
    this.last = "";
    this.waiting = [];
    // Handed on by itself, as the converters hand it.
    this.lose = this.lose.bind(this);
    for (const { what, why, count, names } of first) this.lose(what, why, count, names, "nowhere");
  }

  /** What is lost from here is on this page, `{ pageId }`, or row, `{ rowId }`. */
  on(page) {
    this.page = page;
    this.last = "";
    this.waiting = [];
  }

  /** A block was made on the page: what its words lost is in it. Answers its id. */
  made(blockId) {
    for (const place of this.waiting) place.blockId = blockId;
    this.waiting = [];
    this.last = blockId;
    return blockId;
  }

  /** Those of a part of the words a block was read with are in a block of that part's own. */
  moved(places, blockId) {
    for (const place of places) place.blockId = blockId;
  }

  /**
   * Counts `count` of what has no place, and why; `names` is what each was
   * called. `at` says where: "next", in the block about to be made (a line's
   * words are read before it is); "last", by the one made last (a picture
   * that has no block of its own); a block's id; "page", on the page alone;
   * or, for what is on no page, "nowhere".
   */
  lose(what, why, count = 1, names = [], at = "next") {
    const kind = this.kinds.get(what) ?? { what, why, count: 0, places: [] };
    this.kinds.set(what, kind);
    kind.count += count;
    const named = [names].flat().map(shortName).filter(Boolean).slice(0, count);
    if (!named.length && at !== "nowhere") named.push("");
    for (const name of named) {
      if (kind.places.length >= KIND_PLACES) return;
      const place = { ...(at === "nowhere" ? {} : this.page), ...(name ? { name } : {}) };
      if (Object.keys(place).length === 0) continue;
      kind.places.push(place);
      if (at === "next") this.waiting.push(place);
      else if (at === "last" && this.last) place.blockId = this.last;
      else if (!["last", "page", "nowhere"].includes(at)) place.blockId = at;
    }
  }

  /** The bundle's losses; when their places are more than it keeps, each kind has its share. */
  list() {
    let room = ALL_PLACES;
    let left = this.kinds.size;
    const shares = new Map();
    for (const kind of [...this.kinds.values()].sort((one, other) => one.places.length - other.places.length)) {
      const share = Math.min(kind.places.length, Math.floor(room / left));
      shares.set(kind, share);
      room -= share;
      left -= 1;
    }
    return [...this.kinds.values()].map((kind) => {
      const { places, ...loss } = kind;
      return places.length ? { ...loss, places: places.slice(0, shares.get(kind)) } : loss;
    });
  }
}
