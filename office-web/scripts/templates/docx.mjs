// A Word file of blocks: ["title", …] and so on, each drawn in the look's
// colours with the file's own styles, so that a person changes them in one
// place. Widths are in twentieths of a point (dxa).
import { contentTypes, escape, fontsOf, pieces, properties, relations, theme, zip } from "./package.mjs";

const main = 'xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"';

export function docx(title, look, blocks, language) {
  const { accent, dark, light } = look;
  const margin = look.margin ?? 1247;
  const width = 11906 - margin * 2;
  let lists = 0;
  const runs = (text, over = "") => pieces(text).map((piece) =>
    `<w:r><w:rPr>${piece.bold && !over.includes("<w:b/>") ? "<w:b/><w:bCs/>" : ""}${piece.muted ? '<w:color w:val="767676"/>' : over}</w:rPr><w:t xml:space="preserve">${escape(piece.text)}</w:t></w:r>`).join("");
  const line = (text, { style = "", props = "", over = "" } = {}) =>
    `<w:p><w:pPr>${style && `<w:pStyle w:val="${style}"/>`}${props}</w:pPr>${runs(text, over)}</w:p>`;
  const cell = (content, size, { fill, borders = "", colour, align, bold, span = 1, style = "Cell", tall = 0, top } = {}) => {
    const over = `${bold ? "<w:b/><w:bCs/>" : ""}${colour ? `<w:color w:val="${colour}"/>` : ""}`;
    const text = (Array.isArray(content) ? content : [content]).map((one) => typeof one === "string" && one.startsWith("• ")
      ? line(one.slice(2), { style: "ListBullet", over }) : line(one, { style, over, props: align ? `<w:jc w:val="${align}"/>` : "" })).join("");
    return `<w:tc><w:tcPr><w:tcW w:w="${size}" w:type="dxa"/>${span > 1 ? `<w:gridSpan w:val="${span}"/>` : ""}${borders && `<w:tcBorders>${borders}</w:tcBorders>`}` +
      `${fill ? `<w:shd w:val="clear" w:color="auto" w:fill="${fill}"/>` : ""}${tall ? `<w:tcMar><w:top w:w="${tall}" w:type="dxa"/><w:bottom w:w="${tall}" w:type="dxa"/></w:tcMar>` : ""}` +
      `<w:vAlign w:val="${top ? "top" : "center"}"/></w:tcPr>${text}</w:tc>`;
  };
  const edge = (name, colour, size = 4) => `<w:${name} w:val="${colour ? "single" : "nil"}"${colour ? ` w:sz="${size}" w:space="0" w:color="${colour}"` : ""}/>`;
  const table = (cols, rows, style = "Lined") => {
    const all = cols.reduce((sum, col) => sum + col, 0);
    const sizes = cols.map((col) => Math.round((width * col) / all));
    return `<w:tbl><w:tblPr><w:tblStyle w:val="${style}"/><w:tblW w:w="${sizes.reduce((sum, one) => sum + one, 0)}" w:type="dxa"/><w:tblLayout w:type="fixed"/><w:tblLook w:val="04A0" w:firstRow="1" w:lastRow="0" w:firstColumn="0" w:lastColumn="0" w:noHBand="1" w:noVBand="1"/></w:tblPr>` +
      `<w:tblGrid>${sizes.map((one) => `<w:gridCol w:w="${one}"/>`).join("")}</w:tblGrid>${rows(sizes)}</w:tbl>`;
  };
  const row = (cells, height = 0, head = false) =>
    `<w:tr><w:trPr><w:cantSplit/>${height ? `<w:trHeight w:val="${height}"/>` : ""}${head ? "<w:tblHeader/>" : ""}</w:trPr>${cells}</w:tr>`;
  const draw = {
    title: (text) => line(text, { style: "Title" }),
    subtitle: (text) => line(text, { style: "Subtitle" }),
    h1: (text) => line(text, { style: "Heading1" }),
    h2: (text) => line(text, { style: "Heading2" }),
    p: (text) => line(text),
    right: (text) => line(text, { props: '<w:jc w:val="right"/>' }),
    center: (text) => line(text, { props: '<w:jc w:val="center"/>' }),
    quote: (text) => line(text, { style: "Quote" }),
    gap: () => line("", { style: "Gap" }),
    rule: () => line("", { style: "Gap", props: `<w:pBdr><w:bottom w:val="single" w:sz="8" w:space="1" w:color="${accent}"/></w:pBdr>` }),
    bullets: (items) => items.map((item) => line(item, { style: "ListBullet" })).join(""),
    steps: (items) => {
      lists += 1;
      return items.map((item) => line(item, { style: "ListNumber", props: `<w:numPr><w:ilvl w:val="0"/><w:numId w:val="${lists + 1}"/></w:numPr>` })).join("");
    },
    checks: (items) => items.map((item) => line(`☐  ${item}`, { props: '<w:spacing w:after="60"/><w:ind w:left="340" w:hanging="340"/>' })).join(""),
    // A band of the look's colour over the page's width, with a title and a line under it.
    band: (text, under) => table([1], ([size]) => row(cell([text], size, { fill: accent, colour: "FFFFFF", style: "Title", tall: 160 })) +
      (under ? row(cell(under, size, { fill: light, tall: 60 })) : ""), "Plain") + draw.gap(),
    // Rows under a head, lined; `widths` in parts of the page's width.
    table: (widths, head, rows, { last, aligns = [] } = {}) => table(widths, (sizes) =>
      (head ? row(head.map((text, at) => cell(text, sizes[at], { fill: accent, colour: "FFFFFF", bold: true, align: aligns[at] })).join(""), 400, true) : "") +
      rows.map((cells, at) => {
        const total = last && at === rows.length - 1;
        return row(cells.map((text, n) => cell(text, sizes[n], { align: aligns[n], bold: total, fill: total ? light : undefined })).join(""), 400);
      }).join("")) + draw.gap(),
    // Names and their values, two pairs to a line where `pairs` is 2.
    fields: (entries, pairs = 1) => table(pairs === 2 ? [18, 32, 18, 32] : [22, 78], (sizes) => {
      const lines = [];
      for (let at = 0; at < entries.length; at += pairs) {
        lines.push(row(entries.slice(at, at + pairs).flatMap(([name, value], n) =>
          [cell(name, sizes[n * 2], { fill: light, bold: true, colour: dark }), cell(value, sizes[n * 2 + 1])]).join(""), 420));
      }
      return lines.join("");
    }) + draw.gap(),
    // Side by side without lines: each column its own blocks of plain lines.
    columns: (widths, sides) => table(widths, (sizes) => row(sides.map((side, at) =>
      cell(side.lines, sizes[at], { top: true, tall: side.fill ? 100 : 40, fill: side.fill && light, colour: side.colour, align: side.align, borders: ["top", "left", "bottom", "right"].map((name) => edge(name)).join("") })).join("")), "Plain") + draw.gap(),
    page: () => '<w:p><w:r><w:br w:type="page"/></w:r></w:p>',
  };
  const body = blocks.map(([kind, ...of]) => draw[kind](...of)).join("");
  const fonts = fontsOf(language);
  const rFonts = `<w:rFonts w:ascii="${fonts.latin}" w:hAnsi="${fonts.latin}" w:eastAsia="${fonts.ea}" w:cs="${fonts.latin}"/>`;
  const style = (id, name, pPr, rPr, { based = "Normal", next = "Normal", primary = true } = {}) =>
    `<w:style w:type="paragraph" w:styleId="${id}"><w:name w:val="${name}"/><w:basedOn w:val="${based}"/><w:next w:val="${next}"/>${primary ? "<w:qFormat/>" : ""}<w:pPr>${pPr}</w:pPr><w:rPr>${rPr}</w:rPr></w:style>`;
  const size = (half) => `<w:sz w:val="${half}"/><w:szCs w:val="${half}"/>`;
  const colour = (value) => `<w:color w:val="${value}"/>`;
  const cells = '<w:tblCellMar><w:top w:w="40" w:type="dxa"/><w:left w:w="115" w:type="dxa"/><w:bottom w:w="40" w:type="dxa"/><w:right w:w="115" w:type="dxa"/></w:tblCellMar>';
  const tableStyle = (id, name, borders) =>
    `<w:style w:type="table" w:styleId="${id}"><w:name w:val="${name}"/><w:basedOn w:val="TableNormal"/><w:tblPr>${borders && `<w:tblBorders>${borders}</w:tblBorders>`}${cells}</w:tblPr></w:style>`;
  const styles = `<w:styles ${main}><w:docDefaults><w:rPrDefault><w:rPr>${rFonts}${size(21)}<w:lang w:val="en-US" w:eastAsia="ko-KR"/></w:rPr></w:rPrDefault>` +
    '<w:pPrDefault><w:pPr><w:spacing w:after="120" w:line="288" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>' +
    '<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/></w:style>' +
    style("Title", "Title", '<w:spacing w:before="0" w:after="60" w:line="240" w:lineRule="auto"/>', `<w:b/><w:bCs/>${colour(look.plainTitle ? dark : accent)}${size(48)}`) +
    style("Subtitle", "Subtitle", '<w:spacing w:after="240"/>', colour("767676") + size(24)) +
    style("Heading1", "heading 1", `<w:keepNext/><w:pBdr><w:bottom w:val="single" w:sz="6" w:space="3" w:color="${accent}"/></w:pBdr><w:spacing w:before="280" w:after="120"/><w:outlineLvl w:val="0"/>`, `<w:b/><w:bCs/>${colour(accent)}${size(28)}`) +
    style("Heading2", "heading 2", '<w:keepNext/><w:spacing w:before="200" w:after="80"/><w:outlineLvl w:val="1"/>', `<w:b/><w:bCs/>${colour(dark)}${size(23)}`) +
    style("Quote", "Quote", `<w:pBdr><w:left w:val="single" w:sz="24" w:space="10" w:color="${accent}"/></w:pBdr><w:ind w:left="227"/>`, `<w:i/><w:iCs/>${colour(dark)}`) +
    style("ListBullet", "List Bullet", '<w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr><w:spacing w:after="60"/>', "", { next: "ListBullet" }) +
    style("ListNumber", "List Number", '<w:spacing w:after="60"/>', "", { next: "ListNumber" }) +
    style("Cell", "Table Text", '<w:spacing w:before="20" w:after="20" w:line="264" w:lineRule="auto"/>', size(20), { next: "Cell" }) +
    style("Gap", "Gap", '<w:spacing w:after="0" w:line="200" w:lineRule="exact"/>', size(12), { primary: false }) +
    '<w:style w:type="table" w:default="1" w:styleId="TableNormal"><w:name w:val="Normal Table"/><w:uiPriority w:val="99"/><w:semiHidden/><w:unhideWhenUsed/><w:tblPr><w:tblInd w:w="0" w:type="dxa"/>' +
    '<w:tblCellMar><w:top w:w="0" w:type="dxa"/><w:left w:w="108" w:type="dxa"/><w:bottom w:w="0" w:type="dxa"/><w:right w:w="108" w:type="dxa"/></w:tblCellMar></w:tblPr></w:style>' +
    tableStyle("Lined", "Leafen Lined", ["top", "left", "bottom", "right", "insideH", "insideV"].map((name) => edge(name, "CFCFCF")).join("")) + tableStyle("Plain", "Leafen Plain", "") + "</w:styles>";
  const level = (kind, text) => `<w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="${kind}"/><w:lvlText w:val="${text}"/><w:lvlJc w:val="left"/><w:pPr><w:ind w:left="397" w:hanging="284"/></w:pPr></w:lvl>`;
  const numbering = `<w:numbering ${main}><w:abstractNum w:abstractNumId="0"><w:multiLevelType w:val="hybridMultilevel"/>${level("bullet", "•")}</w:abstractNum>` +
    `<w:abstractNum w:abstractNumId="1"><w:multiLevelType w:val="hybridMultilevel"/>${level("decimal", "%1.")}</w:abstractNum><w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>` +
    `${Array.from({ length: lists }, (_, at) => `<w:num w:numId="${at + 2}"><w:abstractNumId w:val="1"/><w:lvlOverride w:ilvl="0"><w:startOverride w:val="1"/></w:lvlOverride></w:num>`).join("")}</w:numbering>`;
  const section = `<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1247" w:right="${margin}" w:bottom="1134" w:left="${margin}" w:header="624" w:footer="567" w:gutter="0"/></w:sectPr>`;
  return zip({
    "[Content_Types].xml": contentTypes({
      "word/document.xml": "officedocument.wordprocessingml.document.main", "word/styles.xml": "officedocument.wordprocessingml.styles",
      "word/numbering.xml": "officedocument.wordprocessingml.numbering", "word/settings.xml": "officedocument.wordprocessingml.settings",
      "word/theme/theme1.xml": "officedocument.theme",
    }),
    ...properties(title, "word/document.xml"),
    "word/document.xml": `<w:document ${main}><w:body>${body}${section}</w:body></w:document>`,
    "word/_rels/document.xml.rels": relations({
      rId1: ["styles", "styles.xml"], rId2: ["numbering", "numbering.xml"], rId3: ["settings", "settings.xml"], rId4: ["theme", "theme/theme1.xml"],
    }),
    "word/styles.xml": styles,
    "word/numbering.xml": numbering,
    "word/settings.xml": `<w:settings ${main}><w:zoom w:percent="100"/><w:defaultTabStop w:val="720"/><w:compat><w:compatSetting w:name="compatibilityMode" w:uri="http://schemas.microsoft.com/office/word" w:val="15"/></w:compat>` +
      // As in a new document (catalog-apps/office-editor/templates/blank.docx): Hangul drawn in another font than its run's leaves its line as high as it was.
      '<w:docVars><w:docVar w:name="LeafenLineHeightFromRunFont" w:val="1"/></w:docVars></w:settings>',
    "word/theme/theme1.xml": theme(look, fonts),
  });
}
