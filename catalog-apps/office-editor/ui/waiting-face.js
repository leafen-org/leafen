// A face of blank letters, for those whose own face is still coming over the line: an engine draws a letter none of
// its faces has as a box. It is a few hundred bytes, made here, and heavier than any other, which both engines look
// for a letter in last: the letters are drawn in their own face as soon as that comes. After the wait it is taken
// away, for a letter whose face couldn't be had to be seen as the box it is; the presentations, which let go of no
// face, are handed one of boxes over it, a little lighter.

/** The letters faces are read for as they are written (fonts.js filesWritten): wide ones, and those of the scripts written narrow. */
const wide = [[0x1100, 0x11FF], [0x2010, 0x2BFF], [0x2E80, 0x9FFF], [0xA960, 0xA97F], [0xAC00, 0xD7FB], [0xF900, 0xFAFF], [0xFE10, 0xFE6F], [0xFF00, 0xFFEF], [0x1F000, 0x1FAFF], [0x20000, 0x323AF]];
const narrow = [[0x0980, 0x109F], [0x1200, 0x139F], [0x1780, 0x17FF], [0x19E0, 0x19FF], [0x2D80, 0x2DDF], [0xA9E0, 0xA9FF], [0xAA60, 0xAA7F], [0xAB00, 0xAB2F]];
/** Arabic, Hebrew and Hindi: the word processor lends its windows the first face handed that has these, for good. Their own are small, and soon there. */
const lent = [[0x0590, 0x08FF], [0x0900, 0x097F], [0xA8E0, 0xA8FF], [0xFB1D, 0xFDFF], [0xFE70, 0xFEFC]];

const u16 = (...all) => all.flatMap((one) => [(one >> 8) & 255, one & 255]);
const u32 = (...all) => all.flatMap((one) => u16(one >>> 16, one & 65535));
const words = (text) => u16(...[...text].map((letter) => letter.charCodeAt(0)));
const zeros = (count) => Array(count).fill(0);

/** A box as a TrueType glyph: its edge, 60 units wide, between two squares. */
function box(width) {
  const squares = [[60, 0, width - 60, 760], [120, 60, width - 120, 700]];
  // The inner one the other way round, which leaves it empty.
  const points = squares.flatMap(([x, y, right, top], inner) => (inner ? [[x, y], [right, y], [right, top], [x, top]] : [[x, y], [x, top], [right, top], [right, y]]));
  const steps = (at) => points.map((point, n) => point[at] - (n ? points[n - 1][at] : 0));
  return [...u16(2, 60, 0, width - 60, 760), ...u16(3, 7), ...u16(0), ...points.map(() => 1), ...u16(...steps(0)), ...u16(...steps(1))];
}

/** What the faces made here go by: an engine that says which font it was handed says "Added …". */
const family = "…";

/** A TrueType font of this weight that draws each of those letters blank, or as a box, for an engine of this kind; as base64, as it takes one. */
function face(kind, weight, boxes) {
  const advances = [600, 1000, 600];
  const glyphs = advances.map((width) => (boxes ? box(width) : []));
  const names = [[1, family], [2, `Waiting ${weight}`], [4, `${family} ${weight}`], [6, `LeafenWaiting-${weight}`]].map(([id, text]) => [id, words(text)]);
  const groups = [...wide.map((range) => [...range, 1]), ...[...narrow, ...(kind === "pptx" ? lent : [])].map((range) => [...range, 2])].sort(([a], [b]) => a - b);
  let at = 0;
  const offsets = [0, ...glyphs.map((glyph) => (at += glyph.length))];
  let named = 0;
  const tables = {
    "OS/2": [...u16(4, 1000, weight, 5, 0), ...zeros(20), ...u16(0), ...zeros(10), ...u32(0, 0, 0, 0), ...words("LEAF").filter((_, n) => n % 2), ...u16(0x40, 0x20, 0xFFFF),
      ...u16(1160, 65536 - 288, 0, 1160, 288), ...u32(0, 0), ...u16(500, 700, 0, 32, 1)],
    // An empty table of colours: the presentations' own windows, their notes among them, borrow a plain face for good at the first
    // letter that it has, and none of colours.
    ...(kind === "pptx" ? { COLR: zeros(14) } : {}),
    // Every letter of a range as one glyph (format 13).
    cmap: [...u16(0, 1, 3, 10), ...u32(12), ...u16(13, 0), ...u32(16 + groups.length * 12, 0, groups.length), ...groups.flatMap((group) => u32(...group))],
    glyf: glyphs.flat().length ? glyphs.flat() : zeros(4),
    head: [...u32(0x10000, 0x10000, 0, 0x5F0F3CF5), ...u16(0, 1000), ...zeros(16), ...u16(0, 0, 1000, 760, 0, 8, 2, 1, 0)],
    hhea: [...u32(0x10000), ...u16(1160, 65536 - 288, 0, 1000, 0, 0, 1000, 1, 0, 0), ...zeros(8), ...u16(0, advances.length)],
    hmtx: advances.flatMap((width) => u16(width, boxes ? 60 : 0)),
    loca: u32(...offsets),
    maxp: [...u32(0x10000), ...u16(advances.length, 8, 2, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0)],
    name: [...u16(0, names.length, 6 + names.length * 12), ...names.flatMap(([id, text]) => u16(3, 1, 0x409, id, text.length, (named += text.length) - text.length)), ...names.flatMap(([, text]) => text)],
    post: [...u32(0x30000), ...zeros(28)],
  };
  const tags = Object.keys(tables).sort();
  const head = [...u32(0x10000), ...u16(tags.length, 128, 3, tags.length * 16 - 128)], body = [];
  for (const tag of tags) {
    head.push(...[...tag].map((letter) => letter.charCodeAt(0)), ...u32(0, 12 + tags.length * 16 + body.length, tables[tag].length));
    body.push(...tables[tag], ...zeros((4 - (tables[tag].length % 4)) % 4));
  }
  return btoa(String.fromCharCode(...head, ...body));
}

/** The heaviest a face says it is, and the lightest one made here is: a bold face's letters go before its. */
const heaviest = 950, lightest = 720;

/**
 * For an engine (its control and the kind of file it has open): `begun` as a face starts to be read for letters
 * written; `over` once it was, or can't be had, with `hand`, which hands over what came. One wait takes in those begun
 * meanwhile. `drawn` has a presentation's slide drawn again in the faces it has now.
 */
export function waiting(control, kind, drawn) {
  let reading = 0, weight = heaviest, last = Promise.resolve();
  // One after another: a face is taken away only once it was given.
  const next = (step) => (last = last.then(step).catch(() => undefined));
  const give = (boxes) => {
    weight -= 5;
    const data = face(kind, weight, boxes);
    return kind === "pptx" ? control.execute("font.add", { data }).then(drawn) : control.request("font.add", { name: `LeafenWaiting-${weight}.ttf`, data });
  };
  return {
    begun: () => void (reading++ === 0 && weight > lightest && next(() => give(false))),
    over: (hand) => next(async () => {
      reading -= 1;
      if (kind === "pptx") {
        await hand();
        if (!reading) await give(true);
        return;
      }
      // Asked for together, the engine does both before it draws: no box shows between them.
      const gone = reading ? undefined : control.execute("font.remove", { family }).catch(() => undefined);
      await hand();
      await gone;
    }),
  };
}
