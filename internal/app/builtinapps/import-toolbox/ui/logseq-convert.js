// A Logseq graph folder (its ZIP) as a Leafen bundle: the graph as one top
// page, its pages under it (a namespace's pages under their parent) and its
// journals under a "Journals" page, newest first; each page's outline as
// nested bullets — headings, tasks, code, math, quotes, tables, pictures and
// files from its assets — with [[links]], #tags and aliases as page mentions,
// ((block references)) as the text they point at, page properties as a table
// at the top, and what has no place counted. Ids come from page names and
// blocks' content, so the graph's next state carries the same migration on.

import { cellSpans, codeLanguage, createBundle, drawnWidth, isPicture, namedContent } from "./bundle.js";
import { writeLines } from "./line-runs.js";
import { Losses } from "./losses.js";
import { linkedMention, markdownLines, nameKey } from "./markdown.js";
import { readZip } from "./zip.js";

const TASKS = /^(TODO|DOING|NOW|LATER|WAITING|IN-PROGRESS|DONE|CANCELED|CANCELLED)\s+/u;
// A property's line, its name in any script: no space in the name and one
// after its "::", so that a line of code such as std::vector isn't one.
const PROPERTY = /^([^\s:"'`(){}[\]#,|<>*^]+)::(?:\s+(.*))?$/u;
// Those the graph writes for itself and shows no one: a block's id and times,
// a card's next turn, how a query's table stands, where a highlight is in its PDF.
const OWN_PROPERTIES = new RegExp(`^(?:${[
  "id|custom-id|collapsed|heading|ls-type", "logseq\\..+", "(?:created|updated|last-modified)-at|(?:created|last_modified)_at",
  "card-(?:last-interval|repeats|ease-factor|next-schedule|last-reviewed|last-score)", "query-(?:table|properties|sort-by|sort-desc)", "hl-(?:type|page|stamp|color)",
].join("|")})$`, "iu");
// A code block among a block's lines: its language and its code.
const CODE = /^```[ \t]*([\w+#.-]*)[^\n`]*\n(?:([^]*?)\n)?```[ \t]*$/mu;
// Two that say how the block looks, which it does here.
const NUMBERED = /^logseq\.order-list-type::\s+number$/iu;
const PAINTED = /^background[-_]color::\s+(yellow|red|pink|green|blue|purple|gray)$/iu;
const MONTHS = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];
const DAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];

function stableId(text) {
  let hash = 0x811c9dc5;
  for (const char of text) {
    hash ^= char.codePointAt(0);
    hash = Math.imul(hash, 0x01000193) >>> 0;
  }
  return hash.toString(16).padStart(8, "0");
}
const key15 = (text) => `${stableId(text)}${stableId(`${text}\u0000`)}`.slice(0, 15);
const basename = (path) => path.split("/").pop() ?? path;

/** A journal's title in the graph's format (`:journal/page-title-format`, "MMM do, yyyy" by default). */
export function journalTitle(year, month, day, format = "MMM do, yyyy") {
  const date = new Date(Date.UTC(year, month - 1, day));
  const ordinal = (n) => `${n}${n % 100 >= 11 && n % 100 <= 13 ? "th" : ["th", "st", "nd", "rd"][n % 10] ?? "th"}`;
  const tokens = {
    yyyy: String(year), yy: String(year).slice(2), MMMM: MONTHS[month - 1], MMM: MONTHS[month - 1].slice(0, 3),
    MM: String(month).padStart(2, "0"), M: String(month), do: ordinal(day), dd: String(day).padStart(2, "0"), d: String(day),
    EEEE: DAYS[date.getUTCDay()], EEE: DAYS[date.getUTCDay()].slice(0, 3), E: DAYS[date.getUTCDay()].slice(0, 3),
  };
  return format.replace(/yyyy|yy|MMMM|MMM|MM|M|do|dd|d|EEEE|EEE|E/gu, (token) => tokens[token]);
}

/** The outline of a page's Markdown: its properties and nested blocks, each with its lines. */
export function outline(text) {
  const lines = text.replace(/\r\n?/gu, "\n").split("\n");
  const properties = [];
  let index = 0;
  while (index < lines.length && PROPERTY.test(lines[index].trim()) && !/^\s*-\s/u.test(lines[index])) {
    const [, key, value = ""] = PROPERTY.exec(lines[index].trim());
    properties.push({ key, value });
    index += 1;
  }
  const root = { children: [], lines: [] };
  const stack = [{ indent: -1, block: root }];
  let current = null;
  for (; index < lines.length; index += 1) {
    const line = lines[index];
    const bullet = /^(\s*)-(?:\s(.*)|$)/u.exec(line);
    if (bullet) {
      const indent = bullet[1].replace(/\t/gu, "  ").length;
      while (stack.length > 1 && stack.at(-1).indent >= indent) stack.pop();
      current = { children: [], lines: [bullet[2] ?? ""], indent };
      stack.at(-1).block.children.push(current);
      stack.push({ indent, block: current });
    } else if (current) {
      current.lines.push(line.replace(new RegExp(`^\\s{0,${current.indent + 2}}`, "u"), ""));
    } else if (line.trim()) {
      root.children.push({ children: [], lines: [line], indent: 0 });
    }
  }
  return { properties, blocks: root.children };
}

/**
 * A block's lines, and apart from them the properties a person wrote; the
 * graph's own are neither, and those of its look are its `numbered` and its
 * `look`, a block's content. A line inside a code block or another #+BEGIN_…
 * one is no property.
 */
function blockLines(block) {
  const lines = [], properties = [], look = {};
  let end = null, numbered = false;
  for (const line of block.lines) {
    const words = line.trim();
    const property = end ? null : PROPERTY.exec(words);
    if (end) end = end.test(words) ? null : end;
    else if (/^```(?!.*```)/u.test(words)) end = /^```/u;
    else if (/^#\+BEGIN_/iu.test(words)) end = /^#\+END_/iu;
    const painted = property && PAINTED.exec(words);
    if (!property) lines.push(line);
    else if (painted) look.color = `${painted[1].toLowerCase()}_background`;
    else if (NUMBERED.test(words)) numbered = true;
    else if (!OWN_PROPERTIES.test(property[1])) properties.push(words);
  }
  while (lines.length && !lines.at(-1).trim()) lines.pop();
  return { lines, properties, numbered, look };
}

/** Turns a graph's ZIP into a bundle; `progress(done, total)` follows the pages. */
export async function logseqBundle(file, { labels, progress = () => undefined }) {
  const zip = await readZip(file);
  const marker = zip.names.find((name) => /(^|\/)(pages|journals)\/[^/]+\.(md|org)$/iu.test(name) || /(^|\/)logseq\/config\.edn$/u.test(name));
  if (!marker) throw new Error(labels.noGraph);
  const root = marker.slice(0, marker.search(/(pages|journals|logseq)\//u));
  const graph = root.replace(/\/$/u, "").split("/").pop() || "Logseq";
  const losses = new Losses();
  const { lose } = losses;
  const config = zip.has(`${root}logseq/config.edn`) ? await zip.text(`${root}logseq/config.edn`) : "";
  const format = /:journal\/page-title-format\s+"([^"]+)"/u.exec(config)?.[1] ?? "MMM do, yyyy";

  // The pages: their names from their files (a namespace's "/" written "___"
  // or %2F), a title:: property over that, and their aliases.
  const pages = [];
  for (const name of zip.names.filter((entry) => entry.startsWith(root))) {
    const local = name.slice(root.length);
    if (/^(pages|journals)\/[^/]+\.org$/iu.test(local)) { lose(labels.lossOrg, labels.lossOrgWhy, 1, basename(local), "nowhere"); continue; }
    if (/^whiteboards\//u.test(local)) { lose(labels.lossWhiteboard, labels.lossWhiteboardWhy, 1, basename(local), "nowhere"); continue; }
    const journal = /^journals\/(\d{4})_(\d{2})_(\d{2})\.md$/u.exec(local);
    if (!journal && !/^pages\/[^/]+\.md$/u.test(local)) continue;
    const text = await zip.text(name);
    const parsed = outline(text);
    const property = (key) => parsed.properties.find((item) => item.key.toLowerCase() === key)?.value?.trim() ?? "";
    let title;
    if (journal) title = journalTitle(Number(journal[1]), Number(journal[2]), Number(journal[3]), format);
    else {
      const stem = basename(local).replace(/\.md$/u, "");
      let decoded = stem.replaceAll("___", "/");
      try { decoded = decodeURIComponent(decoded); } catch { /* a name with a bare % stays */ }
      title = property("title") || decoded;
    }
    pages.push({
      title, journal: journal ? `${journal[1]}_${journal[2]}_${journal[3]}` : "", parsed, path: name,
      aliases: property("alias").split(",").map((alias) => alias.trim().replace(/^\[\[|\]\]$/gu, "")).filter(Boolean),
    });
  }
  if (pages.length === 0) throw new Error(labels.noGraph);
  const byName = new Map();
  for (const page of pages) {
    page.id = page.journal ? `j-${page.journal}` : `p-${key15(page.title.toLowerCase())}`;
    byName.set(nameKey(page.title), page);
  }
  for (const page of pages) for (const alias of page.aliases) if (!byName.has(nameKey(alias))) byName.set(nameKey(alias), page);
  // A namespace's parents, as pages of their own when the graph has none.
  const placeholders = new Map();
  const parentOf = (page) => {
    if (page.journal) return "journals";
    const parts = page.title.split("/");
    if (parts.length < 2) return "graph";
    const parentName = parts.slice(0, -1).join("/");
    let parent = byName.get(nameKey(parentName)) ?? placeholders.get(nameKey(parentName));
    if (!parent) {
      parent = { title: parentName, id: `p-${key15(parentName.toLowerCase())}`, placeholder: true, parsed: { properties: [], blocks: [] }, aliases: [] };
      placeholders.set(nameKey(parentName), parent);
      parent.parent = parentOf(parent);
    }
    return parent.id;
  };
  for (const page of pages) page.parent = parentOf(page);

  // Blocks with an id:: property, for ((references)) to them.
  const referenced = new Map();
  const collect = (blocks) => {
    for (const block of blocks) {
      const id = block.lines.map((line) => /^id::\s*(\S+)/u.exec(line.trim())?.[1]).find(Boolean);
      if (id) {
        const { lines, properties } = blockLines(block);
        referenced.set(id, (lines[0] ?? properties[0] ?? "").replace(TASKS, ""));
      }
      collect(block.children);
    }
  };
  for (const page of pages) collect(page.parsed.blocks);

  const assets = new Map(zip.names.filter((name) => name.startsWith(`${root}assets/`)).map((name) => [nameKey(basename(name)), name]));
  const usedAssets = new Set();
  const bundle = createBundle({ sourceId: `logseq:${graph}`, sourceName: graph });
  bundle.page({ id: "graph", title: graph });
  const journals = pages.filter((page) => page.journal).sort((left, right) => right.journal.localeCompare(left.journal));
  if (journals.length) bundle.page({ id: "journals", parentId: "graph", title: labels.journals });
  const ordered = [...placeholders.values(), ...pages.filter((page) => !page.journal)]
    .sort((left, right) => left.title.split("/").length - right.title.split("/").length || left.title.localeCompare(right.title));
  let done = 0;
  for (const page of [...ordered, ...journals]) {
    // A namespace's page shows its own name under its parent.
    bundle.page({ id: page.id, parentId: page.parent, title: page.journal ? page.title : page.title.split("/").pop() });
    if (!page.placeholder) {
      losses.on({ pageId: page.id });
      await new PageConverter({ bundle, page, byName, referenced, assets, usedAssets, zip, labels, losses, lose }).convert();
      done += 1;
      progress(done, pages.length);
    }
  }
  const unused = [...assets.values()].filter((path) => !usedAssets.has(path));
  if (unused.length) lose(labels.lossUnusedAsset, labels.lossUnusedAssetWhy, unused.length, unused.map(basename), "nowhere");
  const blob = await bundle.build({ rootIds: ["graph"], losses: losses.list() });
  return { blob, sourceId: `logseq:${graph}`, graph, counts: bundle.counts(), losses: losses.list() };
}

class PageConverter {
  constructor(options) {
    Object.assign(this, options);
    this.seen = new Map();
  }

  idFor(type, content, text) {
    const key = `${type}\u0000${(text ?? []).map((run) => run.insert).join("")}\u0000${JSON.stringify(namedContent(content))}`;
    const count = this.seen.get(key) ?? 0;
    this.seen.set(key, count + 1);
    return `${this.page.id}-${key15(key)}-${count}`;
  }

  block(parentId, type, content, text) {
    return this.losses.made(this.bundle.block({ id: this.idFor(type, content, text), pageId: this.page.id, parentId, type, content, text }));
  }

  async convert() {
    const shown = this.page.parsed.properties.filter((item) => !["title", "alias"].includes(item.key.toLowerCase()));
    if (shown.length) {
      const table = this.block(null, "table", { tableWidth: 2, hasColumnHeader: false, hasRowHeader: true });
      const assets = [];
      for (const item of shown) {
        const lines = this.read(item.value);
        assets.push(...lines.shown());
        this.block(table, "table_row", { cells: [[{ text: item.key }], cellSpans(lines.runs())] });
      }
      this.lose(this.labels.lossProperties, this.labels.lossPropertiesWhy, 1, shown.map((item) => item.key).join(", "), table);
      await this.cellAssets(assets, table, null);
    }
    for (const block of this.page.parsed.blocks) await this.one(block, null);
  }

  async one(block, parentId) {
    const { lines, properties, numbered, look } = blockLines(block);
    for (const line of properties) this.lose(this.labels.lossBlockProperties, this.labels.lossScheduleWhy, 1, line);
    for (const line of lines) {
      if (/^(SCHEDULED|DEADLINE):\s*<[^>]+>/u.test(line.trim())) this.lose(this.labels.lossSchedule, this.labels.lossScheduleWhy, 1, line);
    }
    const text = lines.join("\n");
    const first = lines[0] ?? "";
    // Where the properties stand after a block that holds no words of theirs.
    let id, after = parentId;
    const fence = /^```\s*([\w+#.-]*)\s*\n([\s\S]*?)\n?```\s*$/u.exec(text) ?? /^#\+BEGIN_SRC\s*(\S*)\n([\s\S]*?)\n#\+END_SRC\s*$/iu.exec(text);
    const query = /^#\+BEGIN_QUERY\n([\s\S]*?)\n#\+END_QUERY\s*$/iu.exec(text) ?? /^(\{\{query\s[\s\S]*\}\})$/u.exec(text.trim());
    const math = /^\$\$\n?([\s\S]*?)\n?\$\$\s*$/u.exec(text);
    const quote = /^#\+BEGIN_QUOTE\n([\s\S]*?)\n#\+END_QUOTE\s*$/iu.exec(text);
    if (query) {
      this.lose(this.labels.lossQuery, this.labels.lossQueryWhy, 1, query[1]);
      id = this.block(parentId, "code", { language: codeLanguage("") }, [{ insert: query[1] }]);
    } else if (fence) {
      id = this.block(parentId, "code", { language: codeLanguage(fence[1]) }, fence[2] ? [{ insert: fence[2] }] : []);
    } else if (math) {
      id = this.block(parentId, "equation", { expression: math[1].trim() });
    } else if (quote || /^>\s?/u.test(first)) {
      const body = quote ? quote[1] : lines.map((line) => line.replace(/^>\s?/u, "")).join("\n");
      const own = this.read(body).held();
      id = this.block(parentId, "quote", look, own.runs);
      await this.embeds(own.shown, id);
      await this.lines(own.rest, id);
      after = id;
    } else if (/^\|.*\|\s*$/u.test(first) && lines.length > 1 && /^\|?\s*:?-{3,}/u.test(lines[1])) {
      id = await this.table(lines, parentId);
    } else {
      const heading = /^(#{1,6})\s+(.*)$/su.exec(text);
      const task = TASKS.exec(text);
      let body = heading ? heading[2] : task ? text.slice(task[0].length) : text;
      if (/^\[#[ABC]\]\s*/u.test(body)) {
        this.lose(this.labels.lossPriority, this.labels.lossPriorityWhy, 1, body);
        body = body.replace(/^\[#[ABC]\]\s*/u, "");
      }
      // In a list's item they are its last lines.
      if (!heading) body = [...(body ? [body] : []), ...properties.splice(0)].join("\n");
      // Code written under words of the block's own stands in the block, and the words after it there too.
      const [words, ...inside] = body.split(CODE);
      const { runs, shown, rest } = this.read(words).held();
      if (heading) {
        const level = Math.min(heading[1].length, 4);
        id = this.block(parentId, block.children.length ? `toggle_heading_${Math.min(level, 3)}` : `heading_${level}`, look, runs);
      } else if (task) {
        const state = task[1];
        if (state === "CANCELED" || state === "CANCELLED") this.lose(this.labels.lossCanceled, this.labels.lossCanceledWhy, 1, body);
        id = this.block(parentId, "to_do", { ...look, checked: ["DONE", "CANCELED", "CANCELLED"].includes(state) }, runs);
      } else if (runs.length === 0 && shown.length && block.children.length === 0) {
        // A bullet that only shows a picture or a file is that picture or file.
        await this.embeds(shown, parentId);
        await this.lines(rest, parentId);
        return;
      } else {
        id = this.block(parentId, numbered ? "numbered_list_item" : "bulleted_list_item", look, runs);
      }
      // A heading that folds nothing holds nothing: what it shows stands after it.
      const holder = heading && !block.children.length ? parentId : id;
      await this.embeds(shown, holder);
      await this.lines(rest, holder);
      for (let at = 0; at < inside.length; at += 3) {
        const [language, code, more] = inside.slice(at, at + 3);
        this.block(holder, "code", { language: codeLanguage(language) }, code ? [{ insert: code }] : []);
        await this.lines(this.read(more).parts(), holder);
      }
      after = holder;
    }
    if (properties.length) await this.lines(this.read(properties.join("\n")).parts(), after);
    for (const child of block.children) await this.one(child, id);
  }

  async table(lines, parentId) {
    const rows = lines.filter((line, index) => index !== 1 && line.trim().startsWith("|"))
      .map((line) => line.trim().replace(/^\||\|$/gu, "").split(/(?<!\\)\|/u).map((cell) => cell.trim().replaceAll("\\|", "|")));
    const width = Math.max(...rows.map((row) => row.length));
    const id = this.block(parentId, "table", { tableWidth: width, hasColumnHeader: true, hasRowHeader: false });
    const shown = [];
    for (const row of rows) {
      const cells = row.map((cell) => {
        const lines = this.read(cell);
        shown.push(...lines.shown());
        return cellSpans(lines.runs());
      });
      while (cells.length < width) cells.push([]);
      this.block(id, "table_row", { cells });
    }
    await this.cellAssets(shown, id, parentId);
    return id;
  }

  /** A cell holds words alone: what it showed stands right after the table. */
  async cellAssets(shown, table, parentId) {
    if (shown.length) this.lose(this.labels.lossCellFiles, this.labels.lossCellFilesWhy, shown.length, shown.map((asset) => basename(asset.path)), table);
    await this.embeds(shown, parentId);
  }

  lines(parts, parentId) {
    return writeLines(parts, this.losses, (runs) => this.block(parentId, "paragraph", {}, runs), (shown) => this.embeds(shown, parentId));
  }

  async embeds(embeds, parentId) {
    for (const { path, size } of embeds) {
      this.usedAssets.add(path);
      const content = await this.bundle.file({ id: key15(`asset:${path}`), name: basename(path), data: new Blob([await this.zip.bytes(path)]) });
      if (!content) {
        this.lose(this.labels.lossKept, this.labels.lossKeptWhy, 1, basename(path), "last");
        continue;
      }
      this.block(parentId, ...(isPicture(basename(path)) ? ["image", { ...content, ...size }] : ["file", content]));
    }
  }

  /** A block's words, and the assets its lines show (line-runs.js). */
  read(source) {
    const asset = (target) => {
      const path = this.assets.get(nameKey(basename(decodeURIComponent(target.split("?")[0]))));
      return /(^|\/)assets\//u.test(target) && path ? path : "";
    };
    const mention = (name, label, marks, at, tag) => {
      const page = this.byName.get(nameKey(name.trim()));
      if (page) {
        linkedMention(at, label, tag ? `#${name}` : name, { mention: "page", pageId: page.id }, marks);
        return;
      }
      at.add(label || (tag ? `#${name}` : `[[${name}]]`), marks);
      this.lose(this.labels.lossPageNoFile, this.labels.lossPageNoFileWhy, 1, name);
    };
    return markdownLines(source, {
      losses: this.losses,
      patterns: [
        // A picture given a size: ![](../assets/a.png){:height 200, :width 300}.
        ["sized", /^!\[([^\]]*)\]\(([^)\s]+)\)\{(:(?:width|height)\s[^}]*)\}/u],
        ["math", /^\$([^$\s][^$]*?)\$/u], ["ref", /^\(\(([0-9a-f-]{36})\)\)/u], ["macro", /^\{\{([\s\S]*?)\}\}/u],
        ["wikiLabel", /^\[([^\]]+)\]\(\[\[([^\]]+)\]\]\)/u], ["wiki", /^\[\[([^\]]+)\]\]/u], ["tagLong", /^#\[\[([^\]]+)\]\]/u],
        ["tag", /^#([\p{L}\p{N}_/-]+)/u], ["highlight", /^(\^\^|==)(?=\S)([\s\S]+?\S)\1/u],
      ],
      handle: (name, found, marks, at) => {
        switch (name) {
          case "math": at.add(found[1], { ...marks, equation: found[1] }); return true;
          case "ref": {
            const text = this.referenced.get(found[1]);
            this.lose(this.labels.lossBlockRef, this.labels.lossBlockRefWhy, 1, text ?? found[1]);
            if (text !== undefined) at.walk(text, marks);
            else at.add(found[0], marks);
            return true;
          }
          case "macro": {
            const embed = /^embed\s+\[\[([^\]]+)\]\]$/u.exec(found[1].trim());
            const blockEmbed = /^embed\s+\(\(([0-9a-f-]{36})\)\)$/u.exec(found[1].trim());
            if (embed) mention(embed[1], "", marks, at, false);
            else if (blockEmbed && this.referenced.has(blockEmbed[1])) at.walk(this.referenced.get(blockEmbed[1]), marks);
            else at.add(found[0], marks);
            if (embed || blockEmbed) this.lose(this.labels.lossEmbed, this.labels.lossEmbedWhy, 1, embed?.[1] ?? this.referenced.get(blockEmbed[1]));
            else {
              const macro = this.labels.lossLogseqMacro.replace("{{open}}", "{{").replace("{{close}}", "}}");
              this.lose(macro, this.labels.lossLogseqMacroWhy, 1, found[0]);
            }
            return true;
          }
          case "wikiLabel": mention(found[2], found[1], marks, at, false); return true;
          case "wiki": mention(found[1], "", marks, at, false); return true;
          case "tagLong": mention(found[1], "", marks, at, true); return true;
          case "tag": mention(found[1], "", marks, at, true); return true;
          case "highlight": at.walk(found[2], { ...marks, color: "yellow_background" }); return true;
          case "sized": case "image": case "link": {
            if (/^(https?|mailto):/iu.test(found[2])) return name === "link" ? false : (at.add(found[1] || found[2], { ...marks, link: found[2] }), true);
            const path = asset(found[2]);
            if (path) at.show({ path, size: drawnWidth(name === "sized" ? /:width\s+"?([\d.]+(?:px|%)?)/u.exec(found[3])?.[1] : "") });
            else this.lose(this.labels.lossMissingAsset, this.labels.lossMissingAssetWhy, 1, found[2]);
            if (name === "link" || !path) at.walk(found[1] || found[2], marks);
            return true;
          }
        }
        return false;
      },
    });
  }
}
