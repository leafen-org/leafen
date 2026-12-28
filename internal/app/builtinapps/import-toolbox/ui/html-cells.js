// A table cell of an HTML page — Confluence's, Evernote's — as a cell of
// Leafen's holds it: words alone, with their formatting, links and mentions.
// A cell there also holds paragraphs, lists, tasks, code, pictures and tables:
// each line of theirs is a line of the cell's words, a list's with its mark,
// and the pictures, files and tables stand after the table (cellParts).

const LINE = "p, div, section, li, pre, blockquote, hr, h1, h2, h3, h4, h5, h6";

/** What a cell can't hold as words: the pictures and files (`picture`, their tag) and tables in it, in order, and whether it has lists, code or tables (1 or 0). */
export function cellParts(cell, picture) {
  const table = cell.closest("table");
  // Those of a table inside the cell are that table's.
  const own = (node) => node.parentElement.closest("table") === table;
  return {
    shown: [...cell.querySelectorAll(`${picture}, table`)].filter(own),
    blocks: Number([...cell.querySelectorAll("ul, ol, pre, table")].some(own)),
  };
}

function marker(item, list, at) {
  const task = item.querySelector("en-todo");
  const checked = /(^|\s)checked(\s|$)/u.test(item.className || "") || /--en-checked:\s*true/u.test(item.getAttribute("style") ?? "")
    || task?.getAttribute("checked") === "true";
  if (task || /(^|\s)inline-task-list(\s|$)/u.test(list.className || "") || /--en-todo:\s*true/u.test(list.getAttribute("style") ?? "")) return checked ? "☑ " : "☐ ";
  if (list.tagName === "OL") return `${at + 1}. `;
  return list.parentElement?.closest("ul, ol") ? "◦ " : "• ";
}

/** A copy of a cell whose words are read as one line's: its blocks' lines apart by <br>, its tables left out. */
export function cellLines(cell) {
  const lines = cell.cloneNode(true);
  const doc = cell.ownerDocument;
  for (const table of lines.querySelectorAll("table")) table.remove();
  for (const list of lines.querySelectorAll("ul, ol")) {
    [...list.children].filter((item) => item.tagName === "LI").forEach((item, at) => {
      const mark = marker(item, list, at);
      // The mark goes on the item's first line, a paragraph's or its own words'.
      const first = [...item.childNodes].find((node) => node.nodeType === Node.ELEMENT_NODE || node.textContent.trim());
      (/^(P|DIV)$/u.test(first?.nodeName ?? "") ? first : item).prepend(mark);
    });
  }
  // A task outside a list has its mark where it stands.
  for (const task of lines.querySelectorAll("en-todo")) if (!task.closest("li")) task.replaceWith(task.getAttribute("checked") === "true" ? "☑ " : "☐ ");
  for (const code of lines.querySelectorAll("pre")) {
    const words = doc.createElement("code");
    (code.textContent ?? "").replace(/\n$/u, "").split("\n").forEach((line, at) => words.append(...(at ? [doc.createElement("br"), line] : [line])));
    code.replaceChildren(words);
  }
  const edge = () => {
    const line = doc.createElement("br");
    line.dataset.edge = "";
    return line;
  };
  for (const block of lines.querySelectorAll(LINE)) {
    block.before(edge());
    block.after(edge());
  }
  for (const block of lines.querySelectorAll("ul, ol, pre")) {
    const plain = doc.createElement("span");
    plain.append(...block.childNodes);
    block.replaceWith(plain);
  }
  // One break where two lines meet, none at the cell's ends, and no space around it.
  const walker = doc.createTreeWalker(lines, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT);
  const parts = [];
  while (walker.nextNode()) if (walker.currentNode.nodeType === Node.TEXT_NODE || walker.currentNode.tagName === "BR") parts.push(walker.currentNode);
  const isBreak = (part) => part.nodeType !== Node.TEXT_NODE;
  let last = null;
  for (const part of parts) {
    if (isBreak(part) && part.dataset.edge !== undefined && (!last || isBreak(last))) part.remove();
    else if (isBreak(part)) last = part;
    else {
      if (!last || isBreak(last)) part.textContent = part.textContent.trimStart();
      if (part.textContent) last = part;
    }
  }
  if (last && isBreak(last) && last.dataset.edge !== undefined) last.remove();
  return lines;
}
