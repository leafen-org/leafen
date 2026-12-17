// The spreadsheet's cells formatted in part: a cell some of whose text is bold,
// or of another colour, which an engine that doesn't keep such text writes as
// plain text. Each save gives those the person didn't change their formatting
// back, and names the others (keep-parts.js); a cell the engine wrote with the
// same runs keeps its own. The file as opened and the engine's untouched save of it are
// read once, as the first save comes; a save then reads only itself, and puts
// its sheets together once, so what it costs is its own size — not three files',
// nor a sheet's for each cell.

import { followCells, linesOf } from "./moved-cells.js";
import { bytesOf } from "./zip-parts.js";

const decoder = new TextDecoder();

const unescape = (text) => !text.includes("&") ? text : text.replace(/&(lt|gt|quot|apos|amp|#\d+|#x[0-9a-f]+);/giu, (whole, name) => {
  const known = { lt: "<", gt: ">", quot: "\"", apos: "'", amp: "&" }[name.toLowerCase()];
  if (known) return known;
  const code = name[1].toLowerCase() === "x" ? parseInt(name.slice(2), 16) : parseInt(name.slice(1), 10);
  return Number.isFinite(code) ? String.fromCodePoint(code) : whole;
});

// A run of a string item with properties of its own: <r><rPr> holding at
// least one property, with or without a namespace prefix.
const formattedRun = /<(?:[\w.-]+:)?r>\s*<(?:[\w.-]+:)?rPr>\s*<(?!\/)/u;

/** A string item's text as Excel reads it: its runs' text, without phonetic guides. */
const itemText = (inner) => unescape([...inner.replace(/<(?:[\w.-]+:)?rPh\b[\s\S]*?<\/(?:[\w.-]+:)?rPh>/gu, "")
  .matchAll(/<(?:[\w.-]+:)?t(?:\s[^>]*)?>([\s\S]*?)<\/(?:[\w.-]+:)?t>/gu)].map((match) => match[1]).join(""));

/**
 * A string item's runs as they look: each run's text, and for one with its own
 * formatting whether it is bold, italic, struck, underlined, and the raising,
 * size, colour and face it states.
 */
function runLooks(item) {
  return [...item.matchAll(/<(?:[\w.-]+:)?r>([\s\S]*?)<\/(?:[\w.-]+:)?r>/gu)].map(([, run]) => {
    const props = /<(?:[\w.-]+:)?rPr>([\s\S]*?)<\/(?:[\w.-]+:)?rPr>/u.exec(run)?.[1];
    if (props === undefined) return { text: itemText(run), own: null };
    const element = (name) => new RegExp(`<(?:[\\w.-]+:)?${name}\\b([^>]*?)/?>`, "u").exec(props)?.[1];
    const value = (name) => /\bval="([^"]*)"/u.exec(element(name) ?? "")?.[1];
    const on = (name) => element(name) !== undefined && !/^(?:0|false)$/u.test(value(name) ?? "");
    const color = element("color") === undefined ? undefined : [...element("color").matchAll(/\b(rgb|theme|tint|indexed|auto)="([^"]*)"/gu)]
      .map(([, key, said]) => `${key}=${key === "tint" ? Number(said).toFixed(3) : said.toUpperCase()}`).sort().join(" ");
    const size = value("sz") === undefined ? undefined : String(Number(value("sz")));
    return {
      text: itemText(run),
      own: { flags: [on("b"), on("i"), on("strike"), element("u") === undefined ? "none" : value("u") ?? "single"].join(" "), stated: { vertAlign: value("vertAlign"), size, color, face: value("rFont") } },
    };
  });
}

/**
 * Whether `saved`, a cell's string item now, has the runs `item` had in the file
 * opened: the same texts, each with formatting of its own or not. `strict` asks
 * for their formatting too — the same bold, italic, strike and underline, and
 * what `item` states of the rest (a writer may state a size or face the file
 * left to its default) —, where the file had items of one text formatted
 * otherwise, which an engine keeping one string's runs per text writes alike.
 * Not strict, a format the person gave the whole cell, which the engine gives
 * its runs too, is no formatting lost.
 */
function sameRuns(saved, item, strict) {
  const [now, was] = [runLooks(saved), runLooks(item)];
  return now.length === was.length && now.every((run, at) => {
    const old = was[at];
    if (run.text !== old.text || (run.own === null) !== (old.own === null)) return false;
    if (old.own === null || !strict) return true;
    return run.own.flags === old.own.flags && Object.entries(old.own.stated).every(([key, said]) => said === undefined || run.own.stated[key] === said);
  });
}

/** A workbook's shared strings: each item's inner XML, in order. */
function sharedItems(xml) {
  return [...(xml ?? "").matchAll(/<(?:[\w.-]+:)?si\b[^>]*?(?:\/>|>([\s\S]*?)<\/(?:[\w.-]+:)?si>)/gu)].map((match) => match[1] ?? "");
}

/** A workbook's sheets, by name, and its shared strings part. */
async function workbook(zip) {
  const book = decoder.decode(await bytesOf(zip, "xl/workbook.xml") ?? new Uint8Array());
  const rels = decoder.decode(await bytesOf(zip, "xl/_rels/workbook.xml.rels") ?? new Uint8Array());
  const targets = new Map();
  let strings = "xl/sharedStrings.xml";
  for (const [relation] of rels.matchAll(/<Relationship\b[^>]*>/gu)) {
    const id = /\bId="([^"]*)"/u.exec(relation)?.[1];
    const target = /\bTarget="([^"]*)"/u.exec(relation)?.[1] ?? "";
    const path = target.startsWith("/") ? target.slice(1) : `xl/${target}`;
    if (/\/sharedStrings"/u.test(relation)) strings = path;
    if (id) targets.set(id, path);
  }
  const sheets = new Map();
  for (const [sheet] of book.matchAll(/<(?:[\w.-]+:)?sheet\b[^>]*>/gu)) {
    const name = unescape(/\bname="([^"]*)"/u.exec(sheet)?.[1] ?? "");
    const id = /\br:id="([^"]*)"/u.exec(sheet)?.[1] ?? /\b[\w.-]+:id="([^"]*)"/u.exec(sheet)?.[1];
    if (targets.has(id)) sheets.set(name, targets.get(id));
  }
  return { sheets, strings };
}

/** A shared strings part's items with their text, each read when a cell first has it. */
function stringsOf(xml) {
  const items = sharedItems(xml);
  const texts = new Array(items.length);
  return { items, text: (index) => (texts[index] ??= itemText(items[index])) };
}

// A cell as the programs write it — its reference, look and type in that order, and a value or nothing —, read in
// one go; any other, with a formula or an inline text or its attributes otherwise, is taken apart after.
const prefix = "(?:[\\w.-]+:)?";
const asWritten = ` r="([A-Z]+\\d+)"(?: s="(\\d+)")?(?: t="(\\w+)")?(?:/>|>(?:<${prefix}v>([^<]*)</${prefix}v>)?</${prefix}c>)`;
const otherwise = `\\b([^>]*?)(?:/>|>([\\s\\S]*?)</${prefix}c>)`;
const aCell = new RegExp(`<${prefix}c(?:${asWritten}|${otherwise})`, "gu");

/** A sheet's cells by their reference: the whole element and where it is, its style and type, its text, and what else it holds (a number). */
function cells(xml, strings) {
  const found = new Map();
  for (const match of xml.matchAll(aCell)) {
    let [whole, ref, style = "0", type = "n", value, attributes, inner = ""] = match;
    if (ref === undefined) {
      ref = /\br="([^"]*)"/u.exec(attributes)?.[1];
      if (!ref) continue;
      type = /\bt="([^"]*)"/u.exec(attributes)?.[1] ?? "n";
      style = /\bs="([^"]*)"/u.exec(attributes)?.[1] ?? "0";
      value = /<(?:[\w.-]+:)?v>([\s\S]*?)<\/(?:[\w.-]+:)?v>/u.exec(inner)?.[1];
    }
    let item = null, text = null;
    if (type === "s" && /^\d+$/u.test(value ?? "") && Number(value) < strings.items.length) {
      [item, text] = [strings.items[Number(value)], strings.text(Number(value))];
    } else if (type === "inlineStr") {
      item = /<(?:[\w.-]+:)?is>([\s\S]*?)<\/(?:[\w.-]+:)?is>/u.exec(inner)?.[1] ?? "";
      text = itemText(item);
    }
    found.set(ref, { whole, at: match.index, type, style, item, text, value: item === null ? value : undefined });
  }
  return found;
}

/** Whether the engine wrote `saved`, a cell's string item now, with the runs `item` had in the file opened. */
const engineKept = (saved, item, strict) => typeof saved === "string" && formattedRun.test(saved) && sameRuns(saved, item, strict);

const textOf = async (zip, name) => {
  const bytes = name ? await bytesOf(zip, name) : null;
  return bytes ? decoder.decode(bytes) : null;
};

/**
 * What a workbook's saves are held against, read once: the cells formatted in
 * part of the file as opened, sheet by sheet, and the engine's untouched save
 * of it — its sheets, and a sheet's cells and lines as they are asked for.
 */
export async function openedRuns(original, before) {
  const [had, then] = await Promise.all([original, before].map(workbook));
  const strings = stringsOf(await textOf(original, had.strings));
  const shared = strings.items.some((item) => formattedRun.test(item));
  const formatted = [];
  for (const [sheet, path] of had.sheets) {
    const xml = await textOf(original, path);
    // Most workbooks have none: their cells needn't be read at all.
    if (!xml || (!shared && !xml.includes("inlineStr"))) continue;
    const found = [...cells(xml, strings)].filter(([, cell]) => cell.item !== null && formattedRun.test(cell.item))
      .map(([ref, { item, text }]) => [ref, { item, text }]);
    if (found.length) formatted.push([sheet, found]);
  }
  let thenStrings = null;
  const read = new Map();
  const cellsThen = (sheet) => {
    if (!read.has(sheet)) {
      read.set(sheet, (async () => {
        const xml = await textOf(before, then.sheets.get(sheet));
        if (!xml) return null;
        thenStrings ??= textOf(before, then.strings).then(stringsOf);
        // Only what they hold is looked at again, not where they stood in the part.
        const found = cells(xml, await thenStrings);
        for (const [ref, { type, style, text, value }] of found) found.set(ref, { type, style, text, value });
        return { cells: found, lines: linesOf(found) };
      })());
    }
    return read.get(sheet);
  };
  // Texts the file formats in part in more than one way.
  const ways = new Map();
  for (const [, cells] of formatted) for (const [, { item, text }] of cells) ways.set(text, (ways.get(text) ?? new Set()).add(item));
  const ambiguous = new Set([...ways].filter(([, items]) => items.size > 1).map(([text]) => text));
  return { formatted, sheets: then.sheets, cellsThen, ambiguous };
}

/**
 * Gives cells formatted in part their formatting back where the engine
 * writes their text and look as it did for the file untouched, wherever in
 * the workbook they are now; names the others, whose text or look the person
 * changed. A text the person took away holds no formatting to lose. Answers
 * the parts to write, or none.
 */
export async function keepCellRuns(opened, now, lost) {
  const written = new Map();
  if (!opened.formatted.length) return written;
  const is = await workbook(now);
  let strings = await textOf(now, is.strings);
  const nowStrings = stringsOf(strings);
  // A sheet given another name is the one new name where one old name went.
  const gone = [...opened.sheets.keys()].filter((sheet) => !is.sheets.has(sheet));
  const come = [...is.sheets.keys()].filter((sheet) => !opened.sheets.has(sheet));
  const nameNow = (sheet) => (is.sheets.has(sheet) ? sheet : gone.length === 1 && come.length === 1 ? come[0] : null);
  // Each sheet read once a save, its cells followed from where they were untouched to where they are.
  const read = new Map();
  const sheetOf = async (sheet) => {
    if (!read.has(sheet)) {
      const named = nameNow(sheet);
      const path = named ? is.sheets.get(named) : null;
      const then = await opened.cellsThen(sheet);
      const xml = await textOf(now, path);
      const found = xml ? cells(xml, nowStrings) : null;
      read.set(sheet, { named, path, xml, then: then?.cells ?? null, now: found, follow: then && found ? followCells(then, found) : null });
    }
    return read.get(sheet);
  };
  // Cells formatted in part whose text isn't where it was followed to, looked for in the rest of the workbook.
  const missing = [];
  const kept = new Map();
  const claimed = new Set();
  const keep = (page, ref, item) => {
    claimed.add(`${page.path}!${ref}`);
    if (!kept.has(page)) kept.set(page, []);
    kept.get(page).push({ saved: page.now.get(ref), item });
  };
  for (const [sheet, formatted] of opened.formatted) {
    const page = await sheetOf(sheet);
    if (!page.then || strings === null || (page.named && !page.now)) {
      for (const [ref] of formatted) lost.push({ sheet, ref, was: `${sheet}!${ref}` });
      continue;
    }
    for (const [ref, cell] of formatted) {
      const untouched = page.then.get(ref);
      // An item naming a namespace the saved strings may not declare stays out (as one lost), never a broken part.
      const plain = !/<\/?[\w.-]+:|\s(?!xml:)[\w.-]+:[\w.-]+=/u.test(cell.item);
      const whole = plain && untouched && untouched.text === cell.text;
      const as = (saved) => Boolean(saved && untouched && saved.type === "s" && saved.text === untouched.text && saved.style === untouched.style);
      const places = page.follow?.to(ref) ?? [];
      // Where the engine wrote it with the same runs, it kept them: nothing to give back, nothing lost.
      const own = places.find((at) => !claimed.has(`${page.path}!${at}`) && engineKept(page.now.get(at)?.item, cell.item, opened.ambiguous.has(cell.text)));
      if (own) {
        claimed.add(`${page.path}!${own}`);
        continue;
      }
      const there = places.find((at) => as(page.now.get(at)) && !claimed.has(`${page.path}!${at}`));
      if (there) {
        if (whole) keep(page, there, cell.item);
        else lost.push({ sheet: page.named, ref: there, was: `${sheet}!${ref}` });
        continue;
      }
      missing.push({ sheet, page, ref, cell, whole, untouched, places });
    }
  }
  // The cells that stand with the look and text of one missing, the sheets in order: the rest of the workbook is
  // read only where such a text is somewhere in it still.
  const look = (text, style) => `${style}\x1f${text}`;
  const texts = new Set(missing.length ? nowStrings.items.map((_, index) => nowStrings.text(index)) : []);
  const sought = new Set(missing.filter(({ untouched }) => untouched && texts.has(untouched.text)).map(({ untouched }) => look(untouched.text, untouched.style)));
  const standing = new Map([...sought].map((one) => [one, []]));
  for (const other of sought.size ? opened.sheets.keys() : []) {
    const at = await sheetOf(other);
    for (const [to, saved] of at.now ?? []) if (saved.type === "s") standing.get(look(saved.text, saved.style))?.push({ at, to });
  }
  const twin = ({ cell, untouched }) => JSON.stringify([cell.text, untouched?.style]);
  const twins = new Map();
  for (const one of missing) twins.set(twin(one), (twins.get(twin(one)) ?? 0) + 1);
  for (const one of missing) {
    const { sheet, page, ref, cell, whole, untouched, places } = one;
    // Only where the text came to: not where it stood before, nor where another cell that had it went.
    const found = (untouched && standing.get(look(untouched.text, untouched.style)) || [])
      .filter(({ at, to }) => !claimed.has(`${at.path}!${to}`) && !at.follow?.moved(to));
    if (found.length === 1 && engineKept(found[0].at.now.get(found[0].to)?.item, cell.item, opened.ambiguous.has(cell.text))) {
      claimed.add(`${found[0].at.path}!${found[0].to}`);
      continue;
    }
    if (found.length === 1 && twins.get(twin(one)) === 1 && whole) {
      keep(found[0].at, found[0].to, cell.item);
    } else if (found.length) {
      lost.push({ sheet: found[0].at.named, ref: found[0].to, was: `${sheet}!${ref}` });
    } else {
      // Nowhere: changed where it is, where what stands there came from no other cell; else the person took it away.
      const changed = places.find((at) => page.now.get(at)?.text && !page.follow.moved(at));
      if (changed) lost.push({ sheet: page.named ?? sheet, ref: changed, was: `${sheet}!${ref}` });
    }
  }
  const added = [];
  for (const [page, list] of kept) {
    // The sheet in pieces, between the cells given their formatting back, put together once.
    const pieces = [];
    let from = 0;
    list.sort((a, b) => a.saved.at - b.saved.at);
    for (const { saved, item } of list) {
      const index = nowStrings.items.length + added.length;
      added.push(`<si>${item}</si>`);
      pieces.push(page.xml.slice(from, saved.at), saved.whole.replace(/(<(?:[\w.-]+:)?v>)\d+(<\/(?:[\w.-]+:)?v>)/u, `$1${index}$2`));
      from = saved.at + saved.whole.length;
    }
    pieces.push(page.xml.slice(from));
    written.set(page.path, pieces.join(""));
  }
  if (!added.length) return written;
  strings = strings.replace(/<\/((?:[\w.-]+:)?sst)>/u, (close) => `${added.join("")}${close}`)
    .replace(/(<(?:[\w.-]+:)?sst\b[^>]*\buniqueCount=")(\d+)"/u, (whole, open, count) => `${open}${Number(count) + added.length}"`);
  written.set(is.strings, strings);
  return written;
}
