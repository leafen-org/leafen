// A document kept as the original's Download keeps it where the engine has no
// such format: a web page zipped with its pictures beside it, and an EPUB
// publication — both made of the engine's own web page, its pictures (written
// into it) taken out into files of their own.

/** The bytes' CRC-32, as a zip file's entries carry it. */
const table = Array.from({ length: 256 }, (_, n) => {
  let c = n;
  for (let k = 0; k < 8; k += 1) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
  return c >>> 0;
});
export const crc32 = (bytes: Uint8Array): number => {
  let c = 0xffffffff;
  for (const byte of bytes) c = table[(c ^ byte) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
};

/** A zip file of `files`, in their order, stored as they are (an EPUB's first, its type, must be). */
export function zipOf(files: [name: string, bytes: Uint8Array][]): Uint8Array<ArrayBuffer> {
  const parts: Uint8Array[] = [];
  const central: Uint8Array[] = [];
  let at = 0;
  for (const [name, bytes] of files) {
    const title = new TextEncoder().encode(name);
    const head = new DataView(new ArrayBuffer(30));
    const sum = crc32(bytes);
    // Local header: version 2.0, UTF-8 names (bit 11), stored, no date.
    [[0, 0x04034b50, 4], [4, 20, 2], [6, 0x0800, 2], [8, 0, 2], [14, sum, 4], [18, bytes.length, 4], [22, bytes.length, 4], [26, title.length, 2]]
      .forEach(([offset, value, size]) => (size === 4 ? head.setUint32(offset, value, true) : head.setUint16(offset, value, true)));
    const entry = new DataView(new ArrayBuffer(46));
    [[0, 0x02014b50, 4], [4, 20, 2], [6, 20, 2], [8, 0x0800, 2], [16, sum, 4], [20, bytes.length, 4], [24, bytes.length, 4], [28, title.length, 2], [42, at, 4]]
      .forEach(([offset, value, size]) => (size === 4 ? entry.setUint32(offset, value, true) : entry.setUint16(offset, value, true)));
    parts.push(new Uint8Array(head.buffer), title, bytes);
    central.push(new Uint8Array(entry.buffer), title);
    at += 30 + title.length + bytes.length;
  }
  const size = central.reduce((sum, part) => sum + part.length, 0);
  const end = new DataView(new ArrayBuffer(22));
  [[0, 0x06054b50, 4], [8, files.length, 2], [10, files.length, 2], [12, size, 4], [16, at, 4]]
    .forEach(([offset, value, size4]) => (size4 === 4 ? end.setUint32(offset, value, true) : end.setUint16(offset, value, true)));
  const all = [...parts, ...central, new Uint8Array(end.buffer)];
  const out = new Uint8Array(all.reduce((sum, part) => sum + part.length, 0));
  all.reduce((offset, part) => (out.set(part, offset), offset + part.length), 0);
  return out;
}

const endings: Record<string, string> = { "image/png": "png", "image/jpeg": "jpg", "image/gif": "gif", "image/svg+xml": "svg", "image/webp": "webp", "image/bmp": "bmp" };
type Picture = { name: string; mime: string; bytes: Uint8Array };

/**
 * The page read, its pictures written into it taken out as files under `folder`, each `src` then naming its file:
 * `called` and their number after it, from `from`.
 */
export function pageOf(html: Uint8Array, folder: string, called = "image", from = 1): { page: Document; pictures: Picture[] } {
  const page = new DOMParser().parseFromString(new TextDecoder().decode(html), "text/html");
  const pictures: Picture[] = [];
  for (const image of page.querySelectorAll("img[src^='data:']")) {
    const found = /^data:([^;,]+)(;base64)?,(.*)$/su.exec(image.getAttribute("src") ?? "");
    if (!found) continue;
    const [, mime, coded, data] = found;
    const bytes = coded ? Uint8Array.from(atob(data), (letter) => letter.charCodeAt(0)) : new TextEncoder().encode(decodeURIComponent(data));
    const name = `${folder}/${called}${pictures.length + from}.${endings[mime] ?? "bin"}`;
    pictures.push({ name, mime, bytes });
    image.setAttribute("src", name);
  }
  return { page, pictures };
}

export const encoded = (text: string) => new TextEncoder().encode(text);
const escaped = (text: string) => text.replace(/[&<>"]/gu, (mark) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[mark] ?? mark);

/**
 * The name a zipped web page's page goes by inside it, as the original names it after the file: a bracket becomes an
 * underscore, and any other mark but a dot or an underscore, a space or a letter outside a–z goes ("plan (2)-x.docx"
 * holds "plan_2_x.docx.html").
 */
export const pageNameOf = (name: string): string => name.replace(/[()]/gu, "_").replace(/[^A-Za-z0-9._]/gu, "");

/** The original's Web page (.html, zipped): the page and its pictures in a folder beside it. */
export function zippedPage(html: Uint8Array, stem: string): Uint8Array<ArrayBuffer> {
  const { page, pictures } = pageOf(html, "images");
  const text = `<!DOCTYPE html>\n${page.documentElement.outerHTML}`;
  return zipOf([[`${pageNameOf(stem)}.html`, encoded(text)], ...pictures.map(({ name, bytes }): [string, Uint8Array] => [name, bytes])]);
}

/** The original's EPUB publication: the page as XHTML, its pictures, and the contents of its headings. */
export function epubOf(html: Uint8Array, stem: string): Uint8Array<ArrayBuffer> {
  const { page, pictures } = pageOf(html, "images");
  const title = page.title || stem;
  const language = page.documentElement.lang || "en";
  const headings = [...page.body.querySelectorAll("h1, h2, h3")];
  headings.forEach((heading, n) => heading.id || (heading.id = `heading-${n + 1}`));
  const body = new XMLSerializer().serializeToString(page.body).replace(/^<body[^>]*>|<\/body>$/gu, "");
  const styles = [...page.head.querySelectorAll("style")].map((style) => style.textContent ?? "").join("\n");
  const xhtml = `<?xml version="1.0" encoding="utf-8"?>\n<!DOCTYPE html>\n<html xmlns="http://www.w3.org/1999/xhtml" xml:lang="${escaped(language)}" lang="${escaped(language)}">
<head><meta charset="utf-8"/><title>${escaped(title)}</title>${styles ? `<style>${escaped(styles).replace(/&gt;/gu, ">").replace(/&quot;/gu, '"')}</style>` : ""}</head>
<body>${body}</body>\n</html>\n`;
  const contents = (headings.length ? headings : [page.body]).map((heading) =>
    `<li><a href="text.xhtml${heading === page.body ? "" : `#${heading.id}`}">${escaped(heading === page.body ? title : heading.textContent?.trim() || title)}</a></li>`).join("\n");
  const nav = `<?xml version="1.0" encoding="utf-8"?>\n<!DOCTYPE html>\n<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" lang="${escaped(language)}">
<head><meta charset="utf-8"/><title>${escaped(title)}</title></head>
<body><nav epub:type="toc" id="toc"><ol>\n${contents}\n</ol></nav></body>\n</html>\n`;
  const made = new Date().toISOString().replace(/\.\d+Z$/u, "Z");
  const opf = `<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="id">
<metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
<dc:identifier id="id">urn:uuid:${crypto.randomUUID()}</dc:identifier>
<dc:title>${escaped(title)}</dc:title>
<dc:language>${escaped(language)}</dc:language>
<meta property="dcterms:modified">${made}</meta>
</metadata>
<manifest>
<item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
<item id="text" href="text.xhtml" media-type="application/xhtml+xml"/>
${pictures.map(({ name, mime }, n) => `<item id="image${n + 1}" href="${name}" media-type="${mime}"/>`).join("\n")}
</manifest>
<spine><itemref idref="text"/></spine>
</package>
`;
  const container = `<?xml version="1.0" encoding="utf-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
<rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>
`;
  return zipOf([
    ["mimetype", encoded("application/epub+zip")],
    ["META-INF/container.xml", encoded(container)],
    ["OEBPS/content.opf", encoded(opf)],
    ["OEBPS/nav.xhtml", encoded(nav)],
    ["OEBPS/text.xhtml", encoded(xhtml)],
    ...pictures.map(({ name, bytes }): [string, Uint8Array] => [`OEBPS/${name}`, bytes]),
  ]);
}
