// What a document only read shows in its Tools' side sheets, read of the
// file itself as Word keeps it, with no editor: its citation sources and
// their style (customXml's bibliography, as the word processor's
// references.sources lists them) and its variables (its custom document
// properties written as text, as its file.properties lists them). They stand
// in for the engine the editors' sheets ask (CitationsPanel.tsx,
// VariablesPanel.tsx), answering only what those sheets read.
import { entriesOf, partOf } from "./zip";

const bibliography = "http://schemas.openxmlformats.org/officeDocument/2006/bibliography";
const properties = "http://schemas.openxmlformats.org/officeDocument/2006/custom-properties";
const types = "http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes";

/** A source as the word processor lists one, as far as a sheet only read shows it. */
type Source = { tag: string; kind: string; author: string; corporate: string; editor: string; title: string };

const xmlOf = (text: string) => new DOMParser().parseFromString(text, "application/xml");
const own = (at: Element, name: string) => [...at.children].find((child) => child.localName === name && child.namespaceURI === bibliography);
const words = (at: Element | undefined, name: string) => (at ? own(at, name)?.textContent?.trim() ?? "" : "");

/** Word's people of a role: "Last, First Middle; …", as the word processor lists them. */
function people(source: Element, role: "Author" | "Editor"): string {
  const list = own(own(source, "Author") ?? source, role);
  const named = list ? own(list, "NameList") : undefined;
  return [...(named?.children ?? [])].filter((one) => one.localName === "Person")
    .map((one) => `${words(one, "Last")}, ${[words(one, "First"), words(one, "Middle")].filter(Boolean).join(" ")}`.replace(/, $/u, "")).join("; ");
}

/** The file's parts, each read as text, whose names `wanted` picks. */
async function partsOf(bytes: Uint8Array, wanted: (name: string) => boolean): Promise<string[]> {
  const entries = entriesOf(bytes)?.filter(({ name }) => wanted(name)) ?? [];
  return Promise.all(entries.map(async (entry) => new TextDecoder().decode(await partOf(bytes, entry))));
}

/** The document's citation sources and the style they are cited in. */
async function sourcesOf(bytes: Uint8Array): Promise<{ style: string; sources: Source[] }> {
  let style = "";
  const sources = new Map<string, Source>();
  for (const text of await partsOf(bytes, (name) => /^customXml\/item\d*(_\d+)?\.xml$/iu.test(name))) {
    const root = xmlOf(text).documentElement;
    if (root.localName !== "Sources" || root.namespaceURI !== bibliography) continue;
    style ||= root.getAttribute("StyleName") ?? "";
    for (const source of [...root.children].filter((one) => one.localName === "Source")) {
      const tag = words(source, "Tag");
      if (!tag || sources.has(tag)) continue;
      const corporate = words(own(own(source, "Author") ?? source, "Author"), "Corporate");
      sources.set(tag, { tag, kind: words(source, "SourceType") || "Misc", author: people(source, "Author"), corporate, editor: people(source, "Editor"),
        title: words(source, "Title") });
    }
  }
  return { style, sources: [...sources.values()] };
}

/** The document's variables: its custom properties written as text. */
async function variablesOf(bytes: Uint8Array): Promise<{ name: string; value: string; kind: string }[]> {
  const [text] = await partsOf(bytes, (name) => name === "docProps/custom.xml");
  if (!text) return [];
  return [...xmlOf(text).getElementsByTagNameNS(properties, "property")].flatMap((property) => {
    const value = [...property.children].find((child) => child.namespaceURI === types);
    return value?.localName === "lpwstr" ? [{ name: property.getAttribute("name") ?? "", value: value.textContent ?? "", kind: "lpwstr" }] : [];
  });
}

/** Answers what a Tools' side sheet reads of the document, from its bytes; anything else it would do, nothing. */
export const readTools = (bytes: () => Uint8Array | null) => ({
  execute: async (command: string): Promise<unknown> => {
    const file = bytes();
    if (!file) return undefined;
    if (command === "references.sources") return (await sourcesOf(file)).sources;
    if (command === "references.citationStyle") return { style: (await sourcesOf(file)).style || "MLA" };
    if (command === "file.properties") return { custom: await variablesOf(file) };
    return undefined;
  },
});
