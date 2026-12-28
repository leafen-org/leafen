// What a sheet's part in the file says after its cells, and the parts it names there — its drawing, its charts, its
// pictures —, as what draws them reads them (light-sheet-drawing.js, light-sheet-rules.js, light-sheet-more.js):
// SheetJS keeps none of it. A large workbook's come from its reader (light-sheet-worker.js), which hands on each sheet's
// end (`tail`) without its cells.

const CELLS_END = [..."sheetData"].map((letter) => letter.charCodeAt(0));
const parse = (text) => new DOMParser().parseFromString(text || "<none/>", "application/xml").documentElement;

export const childrenOf = (element, name) => [...(element?.children ?? [])].filter((child) => child.localName === name);
export const childOf = (element, ...names) => names.reduce((at, name) => childrenOf(at, name)[0], element);
/** Every element of a name under one, whatever its prefix. */
export const allOf = (element, name) => [...(element?.getElementsByTagNameNS("*", name) ?? [])];
/** An attribute by its own name, whatever its prefix (an r:id). */
export const attributeOf = (element, name) => [...(element?.attributes ?? [])].find((attribute) => attribute.localName === name && attribute.prefix)?.value ?? null;

/** A part's bytes, or null. */
export function partBytes(book, path) {
  const content = book.files?.[path]?.content;
  if (!content) return null;
  return content instanceof Uint8Array ? content : Uint8Array.from(content);
}

/** A sheet's part from the end of its cells on, as bytes; its last cells' tag is looked for from the end, past which there is little. */
export function tailOf(bytes) {
  for (let at = bytes.length - CELLS_END.length; at >= 0; at -= 1) {
    if (bytes[at] !== CELLS_END[0] || !CELLS_END.every((letter, i) => bytes[at + i] === letter)) continue;
    const end = bytes.indexOf(62, at); // ">"
    return end < 0 ? null : bytes.slice(end + 1);
  }
  return null;
}

const MORE = /<(?:[\w.-]+:)?(?:drawing|legacyDrawing|conditionalFormatting|dataValidations|oleObjects|controls|sparklineGroups|slicerList)\b/u;
/** A sheet's end, in bytes: what its part says after its cells. */
const endOf = (book, path) => {
  const bytes = partBytes(book, path);
  return book.files?.[path]?.tail ?? (bytes && tailOf(bytes));
};
/** Whether a sheet's part says anything that is drawn on its cells or colors them (light-sheet-more.js). */
export const saysMore = (book, path) => MORE.test(new TextDecoder().decode(endOf(book, path) ?? new Uint8Array()));

/** What a sheet's part says after its cells, an element whose children are its; null where it can't be read. */
export function afterCells(book, path) {
  const bytes = partBytes(book, path);
  const tail = endOf(book, path);
  if (!tail) return null;
  const decoder = new TextDecoder();
  const opened = /<(?:[\w.-]+:)?worksheet\b[^>]*>/u.exec(decoder.decode(bytes.subarray(0, 8192)))?.[0];
  const root = opened && parse(opened + decoder.decode(tail));
  return root?.localName === "worksheet" ? root : null;
}

/** An XML part of the file as its root element, or null. */
export function xmlOf(book, path) {
  const bytes = path && partBytes(book, path);
  if (!bytes) return null;
  const root = parse(new TextDecoder().decode(bytes));
  return root.localName === "parsererror" || root.getElementsByTagName("parsererror").length ? null : root;
}

/** A folder's path joined with a target written from it. */
function resolved(folder, target) {
  const out = [];
  for (const part of (target.startsWith("/") ? target.slice(1) : folder + target).split("/")) {
    if (part === "..") out.pop();
    else if (part !== "." && part !== "") out.push(part);
  }
  return out.join("/");
}

/** What a part of the file names by relationship: by each one's id its `kind`, as "chart", and `path` in the file, or the address (`to`) of what is outside it or a link leads to. */
export function relationsOf(book, path) {
  const folder = path.slice(0, path.lastIndexOf("/") + 1);
  const relations = new Map();
  for (const one of childrenOf(xmlOf(book, `${folder}_rels/${path.slice(folder.length)}.rels`), "Relationship")) {
    const [target, kind] = [one.getAttribute("Target") ?? "", (one.getAttribute("Type") ?? "").split("/").at(-1)];
    relations.set(one.getAttribute("Id"), one.getAttribute("TargetMode") === "External" || kind === "hyperlink" ? { kind, to: target } : { kind, path: resolved(folder, target) });
  }
  return relations;
}
