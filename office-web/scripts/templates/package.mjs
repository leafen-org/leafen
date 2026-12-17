// What the template writers share: the ZIP package an office file is, its
// XML's letters, and the theme Word, Excel and PowerPoint files carry.
import { crc32, deflateRawSync } from "node:zlib";

const xmlHead = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>\n';

export const escape = (text) => String(text).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");

/** A ZIP of the parts, in their order, the same bytes for the same parts; `stored` are kept uncompressed. */
export function zip(parts, stored = new Set()) {
  const body = [];
  const directory = [];
  let at = 0;
  for (const [name, content] of Object.entries(parts)) {
    const bytes = typeof content === "string" ? Buffer.from(content.startsWith("<") && !content.startsWith("<?xml") ? xmlHead + content : content) : content;
    const kept = stored.has(name);
    const packed = kept ? bytes : deflateRawSync(bytes, { level: 9 });
    const named = Buffer.from(name);
    const head = Buffer.alloc(26);
    head.writeUInt16LE(20, 0);
    head.writeUInt16LE(0x0800, 2);
    head.writeUInt16LE(kept ? 0 : 8, 4);
    head.writeUInt16LE(0, 6);
    head.writeUInt16LE(((2026 - 1980) << 9) | (1 << 5) | 1, 8);
    head.writeUInt32LE(crc32(bytes), 10);
    head.writeUInt32LE(packed.length, 14);
    head.writeUInt32LE(bytes.length, 18);
    head.writeUInt16LE(named.length, 22);
    const local = Buffer.concat([Buffer.from([0x50, 0x4b, 3, 4]), head, named, packed]);
    const tail = Buffer.alloc(14);
    tail.writeUInt32LE(at, 10);
    directory.push(Buffer.concat([Buffer.from([0x50, 0x4b, 1, 2, 20, 0]), head, tail, named]));
    body.push(local);
    at += local.length;
  }
  const listed = Buffer.concat(directory);
  const end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0);
  end.writeUInt16LE(directory.length, 8);
  end.writeUInt16LE(directory.length, 10);
  end.writeUInt32LE(listed.length, 12);
  end.writeUInt32LE(at, 16);
  return Buffer.concat([...body, listed, end]);
}

/** The relationships part of the targets: id → [kind, target]. */
export function relations(targets) {
  const base = "http://schemas.openxmlformats.org/officeDocument/2006/relationships";
  const one = ([id, [kind, target]]) => `<Relationship Id="${id}" Type="${kind.includes("/") ? kind : `${base}/${kind}`}" Target="${target}"/>`;
  return `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">${Object.entries(targets).map(one).join("")}</Relationships>`;
}

/** The content types part: the overrides, part → type after the office's prefix. */
export function contentTypes(overrides) {
  const one = ([part, type]) => `<Override PartName="/${part}" ContentType="application/vnd.openxmlformats-${type}+xml"/>`;
  return '<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">' +
    '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>' +
    `${Object.entries({ ...overrides, "docProps/core.xml": "package.core-properties", "docProps/app.xml": "officedocument.extended-properties" }).map(one).join("")}</Types>`;
}

/** The parts every Office file has beside its own: its properties and the package's relationships. */
export function properties(title, main) {
  const schemas = 'xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"';
  return {
    "_rels/.rels": relations({
      rId1: ["officeDocument", main],
      rId2: ["http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties", "docProps/core.xml"],
      rId3: ["extended-properties", "docProps/app.xml"],
    }),
    "docProps/core.xml": `<cp:coreProperties ${schemas}><dc:title>${escape(title)}</dc:title></cp:coreProperties>`,
    "docProps/app.xml": '<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"><Application>Leafen</Application></Properties>',
  };
}

/** A theme of the look's colours and letters. */
export function theme({ accent, accent2, dark, light }, fonts) {
  const colour = (name, value) => `<a:${name}><a:srgbClr val="${value}"/></a:${name}>`;
  const letters = `<a:latin typeface="${fonts.latin}"/><a:ea typeface="${fonts.ea}"/><a:cs typeface=""/>`;
  const fill = '<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>';
  const line = (width) => `<a:ln w="${width}" cap="flat" cmpd="sng" algn="ctr">${fill}<a:prstDash val="solid"/><a:miter lim="800000"/></a:ln>`;
  const effect = "<a:effectStyle><a:effectLst/></a:effectStyle>";
  return '<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="Leafen"><a:themeElements><a:clrScheme name="Leafen">' +
    colour("dk1", "1F1F1F") + colour("lt1", "FFFFFF") + colour("dk2", dark) + colour("lt2", light) + colour("accent1", accent) + colour("accent2", accent2) +
    colour("accent3", "7F8C8D") + colour("accent4", "E0A030") + colour("accent5", "5B8DB8") + colour("accent6", "6FA36F") + colour("hlink", "1F5FAE") + colour("folHlink", "6A4C93") +
    `</a:clrScheme><a:fontScheme name="Leafen"><a:majorFont>${letters}</a:majorFont><a:minorFont>${letters}</a:minorFont></a:fontScheme>` +
    `<a:fmtScheme name="Leafen"><a:fillStyleLst>${fill.repeat(3)}</a:fillStyleLst><a:lnStyleLst>${line(6350)}${line(12700)}${line(19050)}</a:lnStyleLst>` +
    `<a:effectStyleLst>${effect.repeat(3)}</a:effectStyleLst><a:bgFillStyleLst>${fill.repeat(3)}</a:bgFillStyleLst></a:fmtScheme></a:themeElements></a:theme>`;
}

/** The letters a language's files are set in: fonts a Windows or Mac computer with Office has, which the editors have stand-ins for. */
export const fontsOf = (language) => ({ latin: "Calibri", ea: language === "ko" ? "맑은 고딕" : "Calibri" });

/** The pieces of a line written with **bold** and ~muted~ words. */
export function pieces(text) {
  return String(text).split(/(\*\*[^*]+\*\*|~[^~]+~)/u).filter(Boolean).map((piece) =>
    piece.startsWith("**") ? { text: piece.slice(2, -2), bold: true } : piece.startsWith("~") && piece.length > 2 ? { text: piece.slice(1, -1), muted: true } : { text: piece });
}
