// Whether two Word files have the same headers and footers. A comparison of
// documents leaves those as the first has them and marks nothing in them, so
// whoever compares is told where they differ (CompareDocuments.tsx).
import { part } from "./docxComments";

const parse = (xml: string) => new DOMParser().parseFromString(xml, "application/xml");
/** What of a header shows: text, a field such as the page number, or a picture. */
const shown = /<(?:\w+:)?(?:t|instrText|fldSimple|sym|drawing|pict|object)[\s>]/u;
/** What it holds, without the marks a word processor numbers its own editing by. */
const within = (xml: string) =>
  xml.replace(/^[^]*?<w:(?:hdr|ftr)\b[^>]*>/u, "").replace(/<\/w:(?:hdr|ftr)>\s*$/u, "").replace(/ (?:w:rsid\w*|w14:(?:paraId|textId))="[^"]*"/gu, "");

/** The headers and footers of a Word file that show anything, each kind once; null of one that isn't a .docx. */
async function headersOf(bytes: Uint8Array): Promise<string | null> {
  const [body, relations] = await Promise.all([part(bytes, "word/document.xml"), part(bytes, "word/_rels/document.xml.rels")]);
  if (!body) return null;
  const targets = new Map([...parse(relations ?? "<none/>").getElementsByTagName("Relationship")].map((one) => [one.getAttribute("Id"), one.getAttribute("Target") ?? ""]));
  const used = new Set<string>();
  for (const [, kind, attributes = ""] of body.matchAll(/<w:(header|footer)Reference\b([^>]*)>/gu)) {
    const target = targets.get(/\br:id="([^"]*)"/u.exec(attributes)?.[1] ?? "");
    if (target) used.add(`${kind} ${/\bw:type="([^"]*)"/u.exec(attributes)?.[1] ?? "default"} ${target}`);
  }
  const held = await Promise.all([...used].map(async (one) => {
    const [kind, type, target = ""] = one.split(" ");
    const xml = await part(bytes, target.startsWith("/") ? target.slice(1) : `word/${target}`);
    return xml && shown.test(xml) ? `${kind} ${type} ${within(xml)}` : "";
  }));
  return [...new Set(held)].filter(Boolean).sort().join("\n");
}

/** Whether both files are ones whose headers and footers can be read here, and they are the same. */
export async function sameHeaders(one: Uint8Array, two: Uint8Array): Promise<boolean> {
  const [first, second] = await Promise.all([headersOf(one), headersOf(two)]);
  return first !== null && first === second;
}
