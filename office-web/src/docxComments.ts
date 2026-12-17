// The comments a Word file holds and the words each is on, read from its
// bytes (word/comments.xml and word/document.xml): what Compare documents'
// "Include comments from the selected document" brings into the comparison.
// The file is read as a zip here, its parts inflated by the browser's own
// DecompressionStream; a part kept otherwise than stored or deflated (or a
// zip64 file) has no comments read.

const W = "http://schemas.openxmlformats.org/wordprocessingml/2006/main";

/** A part of a zip, as text, or null where the zip hasn't it or it can't be read. */
async function part(bytes: Uint8Array, name: string): Promise<string | null> {
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  let end = -1;
  for (let at = bytes.length - 22; at >= Math.max(0, bytes.length - 65_557); at--) {
    if (view.getUint32(at, true) === 0x06054b50) {
      end = at;
      break;
    }
  }
  if (end < 0) return null;
  const decoder = new TextDecoder();
  let at = view.getUint32(end + 16, true);
  for (let n = view.getUint16(end + 10, true); n > 0; n--) {
    if (at + 46 > bytes.length || view.getUint32(at, true) !== 0x02014b50) return null;
    const method = view.getUint16(at + 10, true);
    const size = view.getUint32(at + 20, true);
    const named = view.getUint16(at + 28, true);
    const skip = named + view.getUint16(at + 30, true) + view.getUint16(at + 32, true);
    if (decoder.decode(bytes.subarray(at + 46, at + 46 + named)) === name) {
      const local = view.getUint32(at + 42, true);
      const start = local + 30 + view.getUint16(local + 26, true) + view.getUint16(local + 28, true);
      const data = bytes.slice(start, start + size);
      if (method === 0) return decoder.decode(data);
      if (method !== 8) return null;
      return new Response(new Blob([data]).stream().pipeThrough(new DecompressionStream("deflate-raw"))).text();
    }
    at += 46 + skip;
  }
  return null;
}

/** Each comment of a Word file: its words and the document's words it is on, in the document's order. */
export async function docxComments(bytes: Uint8Array): Promise<{ text: string; on: string }[]> {
  const [comments, body] = await Promise.all([part(bytes, "word/comments.xml"), part(bytes, "word/document.xml")]);
  if (!comments || !body) return [];
  const parse = (xml: string) => new DOMParser().parseFromString(xml, "application/xml");
  const words = (element: Element) =>
    [...element.getElementsByTagNameNS(W, "p")].map((paragraph) => [...paragraph.getElementsByTagNameNS(W, "t")].map((run) => run.textContent ?? "").join(""));
  const said = new Map<string, string>();
  for (const comment of parse(comments).getElementsByTagNameNS(W, "comment")) said.set(comment.getAttributeNS(W, "id") ?? "", words(comment).join("\n").trim());
  // The words between each comment's range start and end, the body walked in order.
  const open = new Map<string, string>();
  const on = new Map<string, string>();
  for (const element of parse(body).getElementsByTagNameNS(W, "*")) {
    const id = element.getAttributeNS(W, "id") ?? "";
    if (element.localName === "commentRangeStart") open.set(id, "");
    else if (element.localName === "commentRangeEnd" && open.has(id)) (on.set(id, open.get(id) ?? ""), open.delete(id));
    else if (element.localName === "t") for (const [key, kept] of open) open.set(key, kept + (element.textContent ?? ""));
  }
  return [...on].filter(([id]) => said.get(id)).map(([id, words]) => ({ text: said.get(id) ?? "", on: words.trim() }));
}
