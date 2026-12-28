// The links of a Word file as docx-preview reads it, before it is drawn (light-page-heads.js markModel): a link the
// file has as a field — HYPERLINK, as an older Word, another program or a table of contents writes one —, which
// docx-preview passes over with the words it shows left as plain ones, is made the link it is; and one in a header,
// a footer or a note is found among its own part's addresses, where docx-preview looks in the text's and opened
// another's or none.

/** Where a field's words say it leads: `to` an address, `anchor` a place in the document; null for a field that is no link. */
function leadsTo(says) {
  if (!/^\s*HYPERLINK\b/iu.test(says)) return null;
  const words = [...says.replace(/^\s*HYPERLINK/iu, "").matchAll(/"((?:[^"\\]|\\.)*)"|\\([a-z])|([^\s"\\]+)/giu)];
  const plain = ([, quoted, , bare]) => (quoted ?? bare)?.replace(/\\(.)/gu, "$1");
  let [to, anchor] = ["", ""];
  for (let at = 0; at < words.length; at += 1) {
    const way = words[at][2]?.toLowerCase();
    if (!way) to ||= plain(words[at]);
    // A place in what it leads to; the words shown over the link and the window it opens in are no address.
    else if (way === "l" || way === "o" || way === "t") anchor = (at += 1) < words.length && way === "l" ? plain(words[at]) ?? "" : anchor;
  }
  return to || anchor ? { to, anchor } : null;
}

const HOLDERS = new Set(["hyperlink", "inserted", "deleted", "smartTag"]);

/** Makes links of the runs a field that is one shows, in `element` and all in it; `addressOf` answers the name an address is kept under. */
function linkFields(element, addressOf) {
  const fields = [];
  const within = (holder) => {
    let link = null;
    holder.children = (holder.children ?? []).flatMap((child) => {
      const marks = child.type === "run" ? (child.children ?? []).filter(({ type }) => type === "complexField" || type === "instruction") : [];
      for (const mark of marks) {
        const field = fields.at(-1);
        if (mark.type === "instruction") field && !field.shows && (field.says += mark.text);
        else if (mark.charType === "begin") fields.push({ says: "", shows: false, link: null });
        else if (mark.charType === "separate" && field) Object.assign(field, { shows: true, link: leadsTo(field.says) });
        else if (mark.charType === "end") fields.pop();
      }
      if (HOLDERS.has(child.type)) within(child);
      const shown = marks.length || child.type !== "run" || holder.type === "hyperlink" ? null : fields.findLast((field) => field.link)?.link;
      if (!shown) {
        // Marks of a field in the link's own words (a page's number) part it from nothing.
        if (!marks.length) link = null;
        return [child];
      }
      if (link?.of === shown) {
        link.made.children.push(child);
        return [];
      }
      link = { of: shown, made: { type: "hyperlink", parent: holder, children: [child], id: shown.to && addressOf(shown.to), anchor: shown.anchor } };
      return [link.made];
    });
  };
  const walk = (one) => {
    if (one.type === "paragraph") within(one);
    else for (const child of one.children ?? []) walk(child);
  };
  walk(element);
}

/** The links of a document as its file has them. */
export function linksAsWord(model) {
  const { documentPart } = model;
  documentPart.rels ??= [];
  const addressOf = (target) => {
    const id = `link-${documentPart.rels.length}`;
    documentPart.rels.push({ id, target, targetMode: "External" });
    return id;
  };
  const owned = (part, element) => {
    if (element.type === "hyperlink" && element.id) {
      const own = part.rels?.find(({ id, targetMode }) => id === element.id && targetMode === "External");
      element.id = own ? addressOf(own.target) : undefined;
    }
    for (const child of element.children ?? []) owned(part, child);
  };
  for (const part of model.parts) {
    for (const element of part === documentPart ? [documentPart.body] : [part.rootElement, ...(part.notes ?? [])]) {
      if (!element) continue;
      if (part !== documentPart) owned(part, element);
      linkFields(element, addressOf);
    }
  }
}
