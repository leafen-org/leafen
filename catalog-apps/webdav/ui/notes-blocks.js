// What a Markdown note's lines are, before they are Leafen's (notes-convert.js):
// its front matter's keys and values, and its blocks — headings, lists and
// tasks, quotes, callouts, code, math, tables, rules, embeds and words.

/**
 * A small YAML front matter: keys with a value, a [list] or "- item" lines.
 * A value written over indented lines — a text after "|" or ">", a long line
 * folded, keys of its own — keeps them all.
 */
export function frontMatter(text) {
  const values = [];
  let current = null;
  for (const line of text.split("\n")) {
    const item = /^\s*-\s+(.*)$/u.exec(line);
    if (item && current && !current.joint) {
      current.value.push(item[1].replace(/^["']|["']$/gu, ""));
      continue;
    }
    const pair = /^([^:#\s][^:]*):\s*(.*)$/u.exec(line);
    if (!pair) {
      if (current && /^\s+\S/u.test(line)) {
        const words = line.trim();
        if (current.joint || current.value.length && !current.holds) {
          const last = current.value.pop() ?? "";
          current.value.push(last ? `${last}${current.joint ?? " "}${words}` : words);
        } else {
          current.holds = true;
          current.value.push(words);
        }
      }
      continue;
    }
    const raw = pair[2].trim();
    const list = /^\[(.*)\]$/u.exec(raw);
    const written = /^([|>])[+-]?\d*[+-]?$/u.exec(raw);
    current = { key: pair[1].trim(), value: list ? list[1].split(",").map((part) => part.trim().replace(/^["']|["']$/gu, "")).filter(Boolean)
      : raw && !written ? [raw.replace(/^["']|["']$/gu, "")] : [], ...(written ? { joint: written[1] === "|" ? "\n" : " " } : {}) };
    values.push(current);
  }
  return values.map(({ key, value }) => ({ key, value }));
}

/** Markdown's blocks: a light parser for what Obsidian notes hold. */
export function parseBlocks(lines) {
  const blocks = [];
  let index = 0;
  const indentOf = (line) => (/^[ \t]*/u.exec(line)?.[0] ?? "").replace(/\t/gu, "    ").length;
  const isBlank = (line) => line.trim() === "";
  const listItem = /^(\s*)([-*+]|\d+[.)])\s+(?:\[([ xX/-])\]\s+)?(.*)$/u;
  const fence = /^\s*(```+|~~~+)\s*([\w#+-]*)/u;
  const tableRule = /^\s*\|?\s*:?-{3,}:?\s*(\|\s*:?-{3,}:?\s*)*\|?\s*$/u;
  // A numbered line whose words begin with another marker, its first number
  // not 1 (a date, "2026. 12. 1. meeting"), goes on the words above it, as
  // CommonMark and Leafen's page import read it: as lists numbered from 1 it
  // would lose the date.
  const dated = (line) => {
    const numbered = /^\s{0,3}(\d{1,9})[.)]\s+(.*)$/u.exec(line);
    return numbered !== null && Number(numbered[1]) !== 1 && listItem.test(numbered[2]);
  };
  const startsBlock = (line) => /^\s{0,3}(#{1,6}\s|>|```|~~~|\$\$|---\s*$|\*\*\*\s*$|___\s*$)/u.test(line) || listItem.test(line) && !dated(line);
  while (index < lines.length) {
    const line = lines[index];
    if (isBlank(line)) { index += 1; continue; }
    const heading = /^\s{0,3}(#{1,6})\s+(.*?)\s*#*\s*$/u.exec(line);
    if (heading) { blocks.push({ type: "heading", level: heading[1].length, text: heading[2] }); index += 1; continue; }
    const opened = fence.exec(line);
    if (opened) {
      const marker = opened[1];
      const body = [];
      index += 1;
      while (index < lines.length && !lines[index].trim().startsWith(marker)) { body.push(lines[index]); index += 1; }
      index += 1;
      blocks.push({ type: "code", lang: opened[2].toLowerCase(), text: body.join("\n") });
      continue;
    }
    if (/^\s*\$\$/u.test(line)) {
      const body = [line.replace(/^\s*\$\$/u, "")];
      let closed = /\$\$\s*$/u.test(body[0]) && body[0].trim() !== "";
      if (closed) body[0] = body[0].replace(/\$\$\s*$/u, "");
      index += 1;
      while (!closed && index < lines.length) {
        if (/\$\$\s*$/u.test(lines[index])) { body.push(lines[index].replace(/\$\$\s*$/u, "")); closed = true; } else body.push(lines[index]);
        index += 1;
      }
      blocks.push({ type: "math", text: body.join("\n").trim() });
      continue;
    }
    if (/^\s{0,3}(---|\*\*\*|___)\s*$/u.test(line)) { blocks.push({ type: "hr" }); index += 1; continue; }
    if (/^\s{0,3}>/u.test(line)) {
      const inner = [];
      for (let fenced = false; index < lines.length; index += 1) {
        const current = lines[index];
        if (/^\s{0,3}>/u.test(current)) {
          const text = current.replace(/^\s{0,3}>\s?/u, "");
          if (fence.test(text)) fenced = !fenced;
          inner.push(text);
          continue;
        }
        // A line of words right under the quote's words goes on them, as
        // CommonMark's lazy line does and as Obsidian shows it ("> a", then
        // "b", then the "> " closing it, the way Leafen's export
        // writes a quote's line breaks); code, a table or another block don't.
        const last = inner[inner.length - 1] ?? "";
        if (fenced || isBlank(current) || isBlank(last) || startsBlock(current) || startsBlock(last) || /^\s*\|/u.test(last)) break;
        inner.push(current);
      }
      const callout = /^\[!([\w-]+)\]([+-]?)\s*(.*)$/u.exec(inner[0] ?? "");
      if (callout) blocks.push({ type: "callout", kind: callout[1].toLowerCase(), fold: callout[2], title: callout[3], children: parseBlocks(inner.slice(1)) });
      else blocks.push({ type: "quote", children: parseBlocks(inner) });
      continue;
    }
    const item = listItem.exec(line);
    if (item) {
      const items = [];
      const base = indentOf(line);
      while (index < lines.length) {
        const current = listItem.exec(lines[index]);
        if (!current || indentOf(lines[index]) !== base) break;
        const sub = [];
        const words = [current[4]];
        index += 1;
        // A line of words right under the item's words goes on them, as
        // CommonMark's lazy line does (Leafen's export writes a
        // list item's line breaks that way); a block's start, a table or a
        // picture's line doesn't.
        while (index < lines.length && words[0].trim() !== "" && !startsBlock(words[0]) && !isBlank(lines[index]) && indentOf(lines[index]) <= base
          && !startsBlock(lines[index]) && !(lines[index].includes("|") && tableRule.test(lines[index + 1] ?? ""))
          && !/^\s*!\[/u.test(lines[index])) {
          words.push(lines[index].trimStart());
          index += 1;
        }
        while (index < lines.length && (isBlank(lines[index]) ? index + 1 < lines.length && indentOf(lines[index + 1]) > base && !isBlank(lines[index + 1])
          : indentOf(lines[index]) > base)) {
          sub.push(lines[index]);
          index += 1;
        }
        const shift = Math.min(...sub.filter((part) => !isBlank(part)).map(indentOf), Infinity);
        const children = parseBlocks(sub.map((part) => part.replace(/\t/gu, "    ").slice(Number.isFinite(shift) ? shift : 0)));
        // An item whose words begin with another marker holds a list of its
        // own, as CommonMark reads it and Leafen's import does:
        // "2026. 12. 1. meeting" is three lists, one in another, "meeting"
        // the last one's item.
        const holds = current[3] === undefined && listItem.test(words[0]);
        items.push({ ordered: /\d/u.test(current[2]), task: current[3] !== undefined, checked: current[3] !== undefined && current[3] !== " ",
          text: holds ? "" : words.join("\n"), children: holds ? [...parseBlocks(words), ...children] : children });
        while (index < lines.length && isBlank(lines[index]) && listItem.test(lines[index + 1] ?? "") && indentOf(lines[index + 1]) === base) index += 1;
      }
      blocks.push({ type: "list", items });
      continue;
    }
    if (line.includes("|") && tableRule.test(lines[index + 1] ?? "")) {
      const cells = (row) => row.trim().replace(/^\|/u, "").replace(/\|$/u, "").split(/(?<!\\)\|/u).map((cell) => cell.trim().replaceAll("\\|", "|"));
      const rows = [cells(line)];
      index += 2;
      while (index < lines.length && lines[index].includes("|") && !isBlank(lines[index])) { rows.push(cells(lines[index])); index += 1; }
      blocks.push({ type: "table", rows });
      continue;
    }
    if (/^\s*!\[\[[^\]]+\]\]\s*$/u.test(line) || /^\s*!\[[^\]]*\]\([^)]+\)\s*$/u.test(line)) {
      blocks.push({ type: "embed", text: line.trim() });
      index += 1;
      continue;
    }
    const paragraph = [];
    while (index < lines.length && !isBlank(lines[index]) && (paragraph.length === 0 || !startsBlock(lines[index]))) {
      paragraph.push(lines[index]);
      index += 1;
    }
    blocks.push({ type: "paragraph", text: paragraph.join("\n") });
  }
  return blocks;
}
