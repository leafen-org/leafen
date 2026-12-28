// The links on a Word document's pictures. The file keeps one with the picture (a DrawingML hlinkClick, an older VML
// shape's href), which docx-preview passes over; so before it reads the file, the run that holds such a picture is
// written as what a link's field shows, which is made the link it is as any other is (light-links.js).

const LINKED = /:hlinkClick\b|<v:\w+\s[^>]*?\bhref=/u;
export const picturesLinked = (xml) => LINKED.test(xml);

const all = (element, name) => [...element.getElementsByTagNameNS("*", name)];
const childOf = (element, ...names) => names.reduce((at, name) => [...(at?.children ?? [])].find((child) => child.localName === name), element);

/** The address a drawing's link has among its part's `addresses`: the drawing's own, or that of the one picture it is. */
function drawingLeads(drawing, addresses) {
  const holder = drawing.firstElementChild;
  const click = childOf(holder, "docPr", "hlinkClick") ?? childOf(holder, "graphic", "graphicData", "pic", "nvPicPr", "cNvPr", "hlinkClick");
  return addresses.get([...(click?.attributes ?? [])].find(({ localName, prefix }) => localName === "id" && prefix)?.value);
}
/** An older picture's. */
const shapeLeads = (picture) => [...picture.children].map((shape) => shape.getAttribute("href")).find(Boolean);

/** The part `xml` of a file with each of its linked pictures as what a link shows; `relations` is what says its addresses, or nothing. */
export function linkPictures(xml, relations) {
  const read = (text) => new DOMParser().parseFromString(text, "application/xml");
  const part = read(xml);
  if (part.getElementsByTagName("parsererror").length) return xml;
  const addresses = new Map(relations ? all(read(relations), "Relationship").map((one) => [one.getAttribute("Id"), one.getAttribute("Target") ?? ""]) : []);
  let linked = false;
  for (const picture of [...all(part, "drawing"), ...all(part, "pict")]) {
    const to = picture.localName === "pict" ? shapeLeads(picture) : drawingLeads(picture, addresses);
    let piece = picture;
    while (piece.parentElement && piece.parentElement.localName !== "r") piece = piece.parentElement;
    const run = piece.parentElement;
    // One a link's own words hold goes where they do; a picture kept in two ways is one.
    if (!to || !run || run.parentElement?.localName === "hyperlink" || run.dataLinked) continue;
    const named = (name) => (run.prefix ? `${run.prefix}:${name}` : name);
    const made = (name, ...within) => {
      const element = part.createElementNS(run.namespaceURI, named(name));
      element.append(...within);
      return element;
    };
    const mark = (kind) => {
      const field = made("fldChar");
      if (run.prefix) field.setAttributeNS(run.namespaceURI, named("fldCharType"), kind);
      else field.setAttribute("fldCharType", kind);
      return made("r", field);
    };
    // Its run holds it alone: what else is written in it stands in runs of its own, in the same letters.
    const letters = childOf(run, "rPr");
    const alone = (pieces) => (pieces.length ? [made("r", ...(letters ? [letters.cloneNode(true)] : []), ...pieces)] : []);
    const written = [...run.childNodes].filter((one) => one !== letters);
    const at = written.indexOf(piece);
    const address = to.replace(/["\\]/gu, "\\$&");
    const says = made("instrText", address.startsWith("#") ? ` HYPERLINK \\l "${address.slice(1)}" ` : ` HYPERLINK "${address}" `);
    const [held] = alone([piece]);
    held.dataLinked = true;
    run.replaceWith(...alone(written.slice(0, at)), mark("begin"), made("r", says), mark("separate"), held, mark("end"), ...alone(written.slice(at + 1)));
    linked = true;
  }
  return linked ? new XMLSerializer().serializeToString(part) : xml;
}
