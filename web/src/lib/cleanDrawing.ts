import { drawingLeftOut } from "@/fileSecurityPolicy.generated";
import { drawingStyle, heldAddress } from "@/lib/drawingStyle";

// A diagram the page draws from its code goes into the page without what would run or
// reach out as it is opened, by the table and the reading of a stored drawing the server
// cleans (internal/servedfiles/drawing.go). Its words stand in HTML within the drawing
// (foreignObject), which the server's cleaning takes out whole: here they stay, held to the
// same. A picture of this server's files may stay too (`ours`).

const leftOut = new Set([...drawingLeftOut.filter((name) => name !== "foreignobject"), "base", "link", "meta", "template"]);

/** The attributes that name an address, of an SVG drawing's elements and of the HTML within them. */
const addressAttributes = new Set(["action", "background", "cite", "data", "formaction", "href", "longdesc", "ping", "poster", "src", "srcset"]);

/**
 * A diagram's SVG with no link in it and nothing it would read outside. Parsed as the page
 * parses markup, in a template, whose content runs and fetches nothing.
 */
export function cleanDrawing(svg: string, ours: (address: string) => boolean): string {
  const holder = document.createElement("template");
  holder.innerHTML = svg;
  for (const element of [...holder.content.querySelectorAll("*")]) {
    const name = element.localName.toLowerCase();
    if (leftOut.has(name) || (name.startsWith("animate") && /href/iu.test(element.getAttribute("attributeName") ?? ""))) {
      element.remove();
      continue;
    }
    for (const attribute of [...element.attributes]) {
      const kept = cleanValue(name, attribute, ours);
      if (kept === null) element.removeAttributeNode(attribute);
      else if (kept !== attribute.value) attribute.value = kept;
    }
    if (name === "style") element.textContent = drawingStyle(element.textContent ?? "", ours);
  }
  // As XML, which the page reads as markup too: a diagram for paper is read as an SVG file (printExportMermaid.ts), where a
  // <br> or an <img> left open is a mistake.
  const writer = new XMLSerializer();
  return [...holder.content.children].map((drawing) => writer.serializeToString(drawing)).join("");
}

/** What an attribute keeps, null for one left out. */
function cleanValue(element: string, attribute: Attr, ours: (address: string) => boolean) {
  const { value } = attribute;
  const name = attribute.localName.toLowerCase();
  if (name.startsWith("on") || /(?:java|vb)script:/iu.test(value.replace(/\s+/gu, ""))) return null;
  // A link in it — a node's `click` line, https or javascript: — keeps its node and goes nowhere.
  if (name === "href" && element === "a") return null;
  if (addressAttributes.has(name)) return heldAddress(value) || ours(value.trim()) ? value : null;
  return drawingStyle(value, ours);
}
