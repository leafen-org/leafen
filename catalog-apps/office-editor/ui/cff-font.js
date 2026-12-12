// Reads an OpenType font with CFF outlines — the Noto Sans KR the
// presentations are handed, which has Hangul, kana, some eight thousand han
// characters, Cyrillic and Greek, and the Noto Sans, Noto Sans Thai and Noto
// Sans Devanagari the spreadsheet's print adds — and writes the part of it a
// PDF embeds: the font program with only the glyphs (and the subroutines they
// call) the document draws. The glyphs keep their numbers and their CIDs, so
// the program a PDF embeds needs no new charset, and every other glyph is an
// empty one of a single byte. A font whose glyphs are keyed by name, as the
// last three are, is read as a CID-keyed one with one font DICT whose CIDs are
// its glyph numbers, and its subset written so: a PDF's CID font takes a
// CID-keyed program.

/** Its tables, by tag, or null when it isn't an OpenType font with CFF outlines. */
function readTables(bytes) {
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  if (bytes.length < 12 || view.getUint32(0) !== 0x4f54544f) return null;
  const tables = new Map();
  for (let index = 0, count = view.getUint16(4); index < count; index += 1) {
    const at = 12 + index * 16, from = view.getUint32(at + 8);
    tables.set(String.fromCharCode(...bytes.subarray(at, at + 4)), bytes.subarray(from, from + view.getUint32(at + 12)));
  }
  return tables;
}

const view = (bytes) => new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);

/** Unicode to glyph, from the cmap's format 12 table, else its format 4 one. */
function readCmap(cmap) {
  const data = view(cmap), glyphs = new Map();
  let format4 = -1, format12 = -1;
  for (let index = 0, count = data.getUint16(2); index < count; index += 1) {
    const at = data.getUint32(4 + index * 8 + 4), format = data.getUint16(at);
    if (format === 12) format12 = at;
    else if (format === 4 && format4 < 0) format4 = at;
  }
  if (format12 >= 0) {
    for (let group = 0, count = data.getUint32(format12 + 12); group < count; group += 1) {
      const at = format12 + 16 + group * 12, first = data.getUint32(at), last = data.getUint32(at + 4), glyph = data.getUint32(at + 8);
      for (let code = first; code <= last; code += 1) glyphs.set(code, glyph + code - first);
    }
  } else if (format4 >= 0) {
    const segments = data.getUint16(format4 + 6) / 2, ends = format4 + 14, starts = ends + segments * 2 + 2;
    const deltas = starts + segments * 2, ranges = deltas + segments * 2;
    for (let segment = 0; segment < segments; segment += 1) {
      const first = data.getUint16(starts + segment * 2), last = data.getUint16(ends + segment * 2);
      const delta = data.getInt16(deltas + segment * 2), range = data.getUint16(ranges + segment * 2);
      for (let code = first; code <= last && code !== 0xffff; code += 1) {
        const glyph = range ? data.getUint16(ranges + segment * 2 + range + (code - first) * 2) : code;
        if (glyph) glyphs.set(code, range ? (glyph + delta) & 0xffff : (code + delta) & 0xffff);
      }
    }
  }
  return glyphs;
}

/** A CFF INDEX at `at`: each item's [start, end) in `data`, and where the INDEX ends. */
function readIndex(data, at) {
  const count = (data[at] << 8) | data[at + 1];
  if (!count) return { items: [], end: at + 2 };
  const size = data[at + 2], offsets = [];
  for (let index = 0; index <= count; index += 1) {
    let offset = 0;
    for (let byte = 0; byte < size; byte += 1) offset = offset * 256 + data[at + 3 + index * size + byte];
    offsets.push(offset);
  }
  const base = at + 2 + (count + 1) * size;
  return { items: offsets.slice(0, -1).map((offset, index) => [base + offset, base + offsets[index + 1]]), end: base + offsets[count] };
}

/** An INDEX of the items, with the smallest offset size that holds them. */
function writeIndex(items) {
  if (!items.length) return new Uint8Array(2);
  const total = items.reduce((sum, item) => sum + item.length, 1);
  const size = total < 0x100 ? 1 : total < 0x10000 ? 2 : total < 0x1000000 ? 3 : 4;
  const out = new Uint8Array(3 + (items.length + 1) * size + total - 1);
  out[0] = items.length >> 8;
  out[1] = items.length & 0xff;
  out[2] = size;
  let offset = 1, at = 3 + (items.length + 1) * size;
  for (let index = 0; index <= items.length; index += 1) {
    for (let byte = 0; byte < size; byte += 1) out[3 + index * size + byte] = (offset >>> ((size - 1 - byte) * 8)) & 0xff;
    if (index < items.length) {
      out.set(items[index], at);
      at += items[index].length;
      offset += items[index].length;
    }
  }
  return out;
}

/** A DICT's entries in order: the operator (12 x as 1200 + x), its operands and their bytes as written. */
function readDict(data, start, end) {
  const entries = [];
  let operands = [], from = start;
  for (let at = start; at < end;) {
    const byte = data[at];
    if (byte <= 21) {
      const operator = byte === 12 ? 1200 + data[at + 1] : byte;
      entries.push({ operator, operands, raw: data.subarray(from, at) });
      at += byte === 12 ? 2 : 1;
      operands = [];
      from = at;
    } else if (byte === 28) {
      operands.push((data[at + 1] << 24 >> 16) | data[at + 2]);
      at += 3;
    } else if (byte === 29) {
      operands.push(view(data).getInt32(at + 1));
      at += 5;
    } else if (byte === 30) {
      at += 1;
      while (at < end && (data[at] & 0x0f) !== 0x0f && (data[at] & 0xf0) !== 0xf0) at += 1;
      at += 1;
      operands.push(Number.NaN);
    } else if (byte <= 246) {
      operands.push(byte - 139);
      at += 1;
    } else if (byte <= 250) {
      operands.push((byte - 247) * 256 + data[at + 1] + 108);
      at += 2;
    } else {
      operands.push(-(byte - 251) * 256 - data[at + 1] - 108);
      at += 2;
    }
  }
  return entries;
}

/** A DICT again, the operators in `given` with these numbers (each five bytes, so a DICT's size never depends on them). */
function writeDict(entries, given) {
  const parts = [];
  for (const { operator, raw } of entries) {
    if (given.has(operator)) {
      for (const number of given.get(operator)) parts.push(29, (number >>> 24) & 0xff, (number >>> 16) & 0xff, (number >>> 8) & 0xff, number & 0xff);
    } else parts.push(...raw);
    if (operator >= 1200) parts.push(12, operator - 1200);
    else parts.push(operator);
  }
  return Uint8Array.from(parts);
}

const entry = (entries, operator) => entries.find((found) => found.operator === operator)?.operands;
const bias = (count) => (count < 1240 ? 107 : count < 33900 ? 1131 : 32768);

/** How many bytes the charset at `at` takes for `glyphs` glyphs, and each glyph's CID. */
function readCharset(data, at, glyphs) {
  const cids = new Uint32Array(glyphs);
  const format = data[at];
  let place = at + 1;
  if (format === 0) {
    for (let glyph = 1; glyph < glyphs; glyph += 1, place += 2) cids[glyph] = (data[place] << 8) | data[place + 1];
  } else {
    for (let glyph = 1; glyph < glyphs;) {
      const first = (data[place] << 8) | data[place + 1];
      const left = format === 1 ? data[place + 2] : (data[place + 2] << 8) | data[place + 3];
      place += format === 1 ? 3 : 4;
      for (let index = 0; index <= left && glyph < glyphs; index += 1, glyph += 1) cids[glyph] = first + index;
    }
  }
  return { cids, length: place - at };
}

/** Each glyph's font DICT, and how many bytes the FDSelect at `at` takes. */
function readFdSelect(data, at, glyphs) {
  const fds = new Uint8Array(glyphs);
  if (data[at] === 0) {
    fds.set(data.subarray(at + 1, at + 1 + glyphs));
    return { fds, length: 1 + glyphs };
  }
  const ranges = (data[at + 1] << 8) | data[at + 2];
  for (let range = 0; range < ranges; range += 1) {
    const place = at + 3 + range * 3;
    const first = (data[place] << 8) | data[place + 1], next = (data[place + 3] << 8) | data[place + 4];
    fds.fill(data[place + 2], first, Math.min(next, glyphs));
  }
  return { fds, length: 3 + ranges * 3 + 2 };
}

/** A DICT entry the reader makes: its operands as five-byte numbers. */
const made = (operator, ...operands) => ({
  operator, operands, raw: Uint8Array.from(operands.flatMap((number) => [29, (number >>> 24) & 0xff, (number >>> 16) & 0xff, (number >>> 8) & 0xff, number & 0xff])),
});

/** A font DICT's Private DICT, read, and the subroutines it names. */
function privateOf(cff, dict) {
  const [size, at] = entry(dict, 18);
  const own = readDict(cff, at, at + size);
  const subrs = entry(own, 19) ? readIndex(cff, at + entry(own, 19)[0]).items : [];
  return { dict, own, subrs };
}

/**
 * A font whose glyphs are keyed by name as a CID-keyed one: its Top DICT
 * with the operators that key a font by CID first (Adobe-Identity-0, as many
 * CIDs as glyphs), its font DICT and its Private DICT in it no more, nor its
 * encoding; one font DICT for every glyph, with the Private DICT; each
 * glyph's CID its number; the two strings the first operator names after
 * the font's own.
 */
function keyedByCid(cff, top, strings, glyphs) {
  const sid = 391 + strings.length;
  return {
    top: [made(1230, sid, sid + 1, 0), ...top.filter(({ operator }) => operator !== 16 && operator !== 18), made(1234, glyphs), made(1236, 0), made(1237, 0)],
    strings: [...strings, new TextEncoder().encode("Adobe"), new TextEncoder().encode("Identity")],
    fonts: [privateOf(cff, [made(18, ...entry(top, 18))])],
    charset: { cids: Uint32Array.from({ length: glyphs }, (_, glyph) => glyph) },
    select: { fds: new Uint8Array(glyphs) },
  };
}

/**
 * The font, read: its glyph for a character, a glyph's advance and CID, its
 * name and the metrics a PDF's font descriptor gives; null when it isn't an
 * OpenType font with CFF outlines.
 */
export function readFont(bytes) {
  const tables = readTables(bytes);
  const cff = tables?.get("CFF ");
  if (!cff || !tables.has("cmap") || !tables.has("hmtx") || !tables.has("hhea") || !tables.has("head")) return null;
  const head = view(tables.get("head")), hhea = view(tables.get("hhea")), hmtx = view(tables.get("hmtx"));
  const unitsPerEm = head.getUint16(18), metrics = hhea.getUint16(34);
  const names = readIndex(cff, cff[2]), tops = readIndex(cff, names.end), strings = readIndex(cff, tops.end);
  const globals = readIndex(cff, strings.end);
  const read = readDict(cff, ...tops.items[0]);
  if (!entry(read, 17)) return null;
  const charStrings = readIndex(cff, entry(read, 17)[0]);
  const glyphs = charStrings.items.length;
  const own = strings.items.map(([start, end]) => cff.subarray(start, end));
  let keyed;
  if (entry(read, 1230) && entry(read, 1236) && entry(read, 1237)) {
    keyed = {
      top: read, strings: own, fonts: readIndex(cff, entry(read, 1236)[0]).items.map(([start, end]) => privateOf(cff, readDict(cff, start, end))),
      charset: readCharset(cff, entry(read, 15)[0], glyphs), select: readFdSelect(cff, entry(read, 1237)[0], glyphs),
    };
  } else if (entry(read, 18)) keyed = keyedByCid(cff, read, own, glyphs);
  else return null;
  const { top, fonts, charset, select } = keyed;
  const os2 = tables.has("OS/2") ? view(tables.get("OS/2")) : null;
  const scale = (value) => Math.round((value * 1000) / unitsPerEm);
  return {
    cff, top, names, strings: keyed.strings, globals: globals.items, charStrings: charStrings.items, fonts, charset, select,
    name: String.fromCharCode(...cff.subarray(...names.items[0])).replace(/[^!-~]|[()<>[\]{}/%#]/gu, ""),
    glyphOf: (() => {
      let map = null;
      return (code) => (map ??= readCmap(tables.get("cmap"))).get(code);
    })(),
    advance: (glyph) => scale(hmtx.getUint16(Math.min(glyph, metrics - 1) * 4)),
    cid: (glyph) => charset.cids[glyph],
    box: [head.getInt16(36), head.getInt16(38), head.getInt16(40), head.getInt16(42)].map(scale),
    ascent: scale(os2 ? os2.getInt16(68) : hhea.getInt16(4)),
    descent: scale(os2 ? os2.getInt16(70) : hhea.getInt16(6)),
    capHeight: scale(os2 && os2.getUint16(0) >= 2 ? os2.getInt16(88) : head.getInt16(42)),
  };
}

/**
 * A glyph's charstring with every subroutine it calls written in place
 * (each call's index taken out, each subroutine's return left out), so the
 * subset needs no subroutines. Throws where a charstring computes what it
 * calls.
 */
function flattened(font, glyph) {
  const { cff } = font, fd = font.select.fds[glyph], subrs = font.fonts[fd]?.subrs ?? [];
  const localBias = bias(subrs.length), globalBias = bias(font.globals.length);
  const out = [], stack = [];
  let stems = 0, ended = false;
  const run = ([start, end], depth) => {
    if (depth > 10) throw new Error("subroutines nest too deep");
    for (let at = start; at < end && !ended;) {
      const byte = cff[at];
      if (byte === 28 || byte >= 32) {
        const length = byte === 28 ? 3 : byte <= 246 ? 1 : byte <= 254 ? 2 : 5;
        const value = byte === 28 ? (cff[at + 1] << 24 >> 16) | cff[at + 2] : byte <= 246 ? byte - 139
          : byte <= 250 ? (byte - 247) * 256 + cff[at + 1] + 108 : byte <= 254 ? -(byte - 251) * 256 - cff[at + 1] - 108
            : view(cff).getInt32(at + 1) / 65536;
        stack.push({ value, at: out.length });
        for (let index = 0; index < length; index += 1) out.push(cff[at + index]);
        at += length;
        continue;
      }
      at += 1;
      if (byte === 10 || byte === 29) {
        const called = stack.pop();
        if (!called) throw new Error("a call without its subroutine");
        out.length = called.at;
        const item = byte === 10 ? subrs[called.value + localBias] : font.globals[called.value + globalBias];
        if (!item) throw new Error("no such subroutine");
        run(item, depth + 1);
      } else if (byte === 11) {
        return;
      } else if (byte === 14) {
        out.push(14);
        ended = true;
      } else if (byte === 12) {
        // Flex and its kind clear the stack; arithmetic would make what is called unknowable.
        if (cff[at] >= 3 && cff[at] <= 30) throw new Error("a charstring computes");
        out.push(12, cff[at]);
        at += 1;
        stack.length = 0;
      } else if (byte === 19 || byte === 20) {
        stems += stack.length >> 1;
        stack.length = 0;
        const mask = (stems + 7) >> 3;
        out.push(byte);
        for (let index = 0; index < mask; index += 1) out.push(cff[at + index]);
        at += mask;
      } else {
        if (byte === 1 || byte === 3 || byte === 18 || byte === 23) stems += stack.length >> 1;
        out.push(byte);
        stack.length = 0;
      }
    }
  };
  run(font.charStrings[glyph], 0);
  if (!ended) out.push(14);
  return Uint8Array.from(out);
}

/**
 * The CFF program with only these glyphs (and .notdef), numbered from 1 in
 * the font's order and keeping their CIDs, and no subroutines.
 */
export function subsetProgram(font, glyphs) {
  const { cff } = font, kept = [...new Set([0, ...glyphs])].sort((a, b) => a - b);
  const charStrings = writeIndex(kept.map((glyph) => flattened(font, glyph)));
  const charset = Uint8Array.from([0, ...kept.slice(1).flatMap((glyph) => [font.cid(glyph) >> 8, font.cid(glyph) & 0xff])]);
  const select = Uint8Array.from([0, ...kept.map((glyph) => font.select.fds[glyph])]);
  const privates = font.fonts.map(({ own }) => writeDict(own.filter(({ operator }) => operator !== 19), new Map()));
  const head = cff.subarray(0, cff[2]), names = cff.subarray(cff[2], font.names.end), globals = writeIndex([]);
  const strings = writeIndex(font.strings);
  // Sizes first (every offset a DICT names is five bytes), then the places.
  const offsets = (charsetAt, charStringsAt, fdArrayAt, selectAt) => new Map([[15, [charsetAt]], [17, [charStringsAt]], [1236, [fdArrayAt]], [1237, [selectAt]]]);
  const top = (at) => writeIndex([writeDict(font.top, at)]);
  const fdArray = (places) => writeIndex(font.fonts.map(({ dict }, fd) => writeDict(dict, new Map([[18, [privates[fd].length, places[fd]]]]))));
  const charsetAt = head.length + names.length + top(offsets(0, 0, 0, 0)).length + strings.length + globals.length;
  const selectAt = charsetAt + charset.length, charStringsAt = selectAt + select.length, fdArrayAt = charStringsAt + charStrings.length;
  let at = fdArrayAt + fdArray(privates.map(() => 0)).length;
  const places = privates.map((own) => {
    const place = at;
    at += own.length;
    return place;
  });
  const parts = [head, names, top(offsets(charsetAt, charStringsAt, fdArrayAt, selectAt)), strings, globals, charset, select, charStrings, fdArray(places), ...privates];
  const out = new Uint8Array(at);
  let place = 0;
  for (const part of parts) {
    out.set(part, place);
    place += part.length;
  }
  return out;
}
