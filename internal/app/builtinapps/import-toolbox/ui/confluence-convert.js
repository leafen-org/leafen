// A Confluence space's HTML export (Space settings › Export › HTML) as a
// Leafen bundle: the space as one top page with its page tree, each page's
// body as blocks with formatted text, embedded pictures and attachments as
// files, and what Leafen has no place for counted as the bundle's losses.
// Ids come from Confluence's page ids and attachment paths, so the next
// export of the same space makes the same ones.

import { cellSpans, codeLanguage, createBundle, drawnWidth, isPicture, namedContent } from "./bundle.js";
import { cellLines, cellParts } from "./html-cells.js";
import { LineRuns, writeLines } from "./line-runs.js";
import { Losses } from "./losses.js";
import { readZip } from "./zip.js";

/** A link's path in the export, its letters composed: an export packed again on a Mac has them in parts (nameKey, markdown.js). */
const linkedPath = (href) => decodeURIComponent(href).normalize("NFC");

const PANELS = {
  information: { icon: "ℹ️", color: "blue_background" },
  tip: { icon: "✅", color: "green_background" },
  note: { icon: "📝", color: "yellow_background" },
  warning: { icon: "⚠️", color: "red_background" },
};

const LAYOUT = /(^|\s)(contentLayout2|columnLayout|sectionColumnWrapper|sectionMacro|cell|innerCell|columnMacro|table-wrap)(\s|$)/u;

function stableId(text) {
  let hash = 0x811c9dc5;
  for (const char of text) {
    hash ^= char.codePointAt(0);
    hash = Math.imul(hash, 0x01000193) >>> 0;
  }
  return hash.toString(16).padStart(8, "0");
}

// A bundle's file ids are 15 letters, digits, "_" or "-".
function fileKey(path) {
  return `${stableId(path)}${stableId(`${path}\u0000`)}`.slice(0, 15);
}

/** Turns an export into a bundle; `progress(done, total)` follows the pages. */
export async function confluenceBundle(file, { labels, progress = () => undefined }) {
  const zip = await readZip(file);
  const indexPath = zip.names.filter((name) => /(^|\/)index\.html$/iu.test(name)).sort((a, b) => a.length - b.length)[0];
  if (!indexPath) throw new Error(labels.noIndex);
  const root = indexPath.slice(0, indexPath.length - "index.html".length);
  const parser = new DOMParser();
  const indexDoc = parser.parseFromString(await zip.text(indexPath), "text/html");
  const spaceName = (indexDoc.querySelector("#title-text")?.textContent ?? indexDoc.title ?? "").replace(/\s*:\s*.*$/u, "").trim()
    || labels.space;
  const losses = new Losses();

  // The page tree: each page file and the page it sits under.
  const pageFiles = zip.names.filter((name) => name.startsWith(root) && name.endsWith(".html") && name !== indexPath
    && !name.slice(root.length).includes("/"));
  const pages = new Map();
  const idOf = (fileName) => {
    const match = /_(\d+)\.html$/u.exec(fileName) ?? /^(\d+)\.html$/u.exec(fileName);
    return `page-${match ? match[1] : stableId(fileName)}`;
  };
  for (const path of pageFiles) {
    const fileName = path.slice(root.length).normalize("NFC");
    pages.set(fileName, { path, fileName, id: idOf(path.slice(root.length)), parent: "space", title: "" });
  }
  // The pages in the tree's order, as the space lists them: the archive's
  // own order is its files' (2026-11-18: a next export's new "Changelog",
  // after "Design" in the tree, came first among Home's pages, its file
  // standing before Design's in the ZIP). Pages the tree doesn't name follow.
  const treeOrder = new Set();
  for (const link of indexDoc.querySelectorAll("li > a[href$='.html']")) {
    const page = pages.get(linkedPath(link.getAttribute("href") ?? ""));
    if (!page) continue;
    page.title = link.textContent?.trim() ?? "";
    const parentLink = link.parentElement?.parentElement?.closest("li")?.querySelector(":scope > a[href$='.html']");
    const parent = parentLink ? pages.get(linkedPath(parentLink.getAttribute("href") ?? "")) : null;
    if (parent) page.parent = parent.id;
    treeOrder.add(page);
  }
  for (const page of pages.values()) treeOrder.add(page);

  // The space's key, which a renamed space keeps, names the source.
  const keyCell = [...indexDoc.querySelectorAll("th")].find((cell) => cell.textContent?.trim() === "Key")?.nextElementSibling;
  const spaceKey = keyCell?.textContent?.trim() || root.replace(/\/$/u, "") || spaceName;
  const named = new Map(zip.names.map((name) => [name.normalize("NFC"), name]));
  return spaceBundle({
    spaceKey, spaceName, files: { has: (path) => named.has(path), bytes: (path) => zip.bytes(named.get(path)) }, root: root.normalize("NFC"), labels, losses, progress,
    pages: [...treeOrder].map((page) => ({
      ...page,
      html: () => zip.text(page.path),
      // A page the tree didn't name is titled by its own heading.
      titleOf: (doc) => {
        const heading = (doc.querySelector("#title-text")?.textContent ?? doc.title ?? "").trim();
        return (heading.startsWith(`${spaceName} : `) ? heading.slice(spaceName.length + 3) : heading) || page.fileName.replace(/\.html$/u, "");
      },
    })),
  });
}

/**
 * A space as a bundle, however it was read: the space as one top page and
 * its pages under their parents in the tree's order, each page's HTML — an
 * export's, or the API's storage format made into it — as blocks, and its
 * comments when the API gave them (`comments`). `files` gives the
 * attachments by their path (`has`, `bytes`).
 */
export async function spaceBundle({ spaceKey, spaceName, pages, files, root, labels, losses, progress = () => undefined }) {
  const sourceId = `confluence:${spaceKey}`;
  const bundle = createBundle({ sourceId, sourceName: spaceName });
  bundle.page({ id: "space", title: spaceName });
  const byFileName = new Map(pages.map((page) => [page.fileName, page]));
  const ids = new Set(pages.map((page) => page.id));
  for (const page of pages) if (page.parent !== "space" && !ids.has(page.parent)) page.parent = "space";
  // Pages under their parents, in the tree's order.
  const ordered = [];
  const placed = new Set();
  const place = (parentId) => {
    for (const page of pages) {
      if (page.parent === parentId && !placed.has(page.id)) {
        placed.add(page.id);
        ordered.push(page);
        place(page.id);
      }
    }
  };
  place("space");
  for (const page of pages) if (!placed.has(page.id)) { page.parent = "space"; ordered.push(page); }

  const parser = new DOMParser();
  let done = 0;
  for (const page of ordered) {
    const doc = parser.parseFromString(await page.html(), "text/html");
    bundle.page({ id: page.id, parentId: page.parent, title: page.title || page.titleOf?.(doc) || page.fileName.replace(/\.html$/u, "") });
    losses.on({ pageId: page.id });
    await new PageConverter({ zip: files, root, bundle, pages: byFileName, page, losses, labels }).convert(doc);
    for (const comment of await page.comments?.() ?? []) bundle.comment({ ...comment, pageId: page.id });
    done += 1;
    progress(done, ordered.length);
  }
  const blob = await bundle.build({ rootIds: ["space"], losses: losses.list() });
  return { blob, sourceId, space: spaceName, counts: bundle.counts(), losses: losses.list() };
}

class PageConverter {
  constructor({ zip, root, bundle, pages, page, losses, labels }) {
    Object.assign(this, { zip, root, bundle, pages, page, losses, lose: losses.lose, labels });
    this.seen = new Map();
    this.usedFiles = new Set();
  }

  // A block's id comes from what it is — its kind, text and content — and
  // how many like it came before on the page, not from where it stands: a
  // line added above in the next export leaves the others' ids as they were.
  idFor(type, content, text) {
    const key = `${type}\u0000${(text ?? []).map((run) => run.insert).join("")}\u0000${JSON.stringify(namedContent(content))}`;
    const count = this.seen.get(key) ?? 0;
    this.seen.set(key, count + 1);
    return `${this.page.id}-${stableId(key)}${stableId(`${key}\u0000`)}-${count}`;
  }

  block(parentId, type, content, text) {
    return this.losses.made(this.bundle.block({ id: this.idFor(type, content, text), pageId: this.page.id, parentId, type, content, text }));
  }

  async convert(doc) {
    const body = doc.querySelector("#main-content") ?? doc.body;
    await this.nodes(body.childNodes, null);
    // Attachments the page lists but doesn't show, as file blocks at its end.
    for (const link of doc.querySelectorAll(".pageSection.group a[href*='attachments/']")) {
      const path = this.resolve(link.getAttribute("href") ?? "");
      if (!path || this.usedFiles.has(path.replace(/^missing:/u, ""))) continue;
      await this.fileBlock(null, "file", path, link.textContent?.trim() || path.split("/").pop());
    }
  }

  resolve(href) {
    if (!href || /^[a-z]+:/iu.test(href) || href.startsWith("#")) return "";
    const path = `${this.root}${linkedPath(href.split(/[?#]/u)[0])}`.replace(/\/\.\//gu, "/");
    return this.zip.has(path) ? path : `missing:${path}`;
  }

  async fileBlock(parentId, type, path, name, size = {}) {
    if (path.startsWith("missing:")) {
      this.usedFiles.add(path.slice("missing:".length));
      this.lose(this.labels.lossMissingFile, this.labels.lossMissingFileWhy, 1, name, "last");
      return;
    }
    this.usedFiles.add(path);
    let data;
    try {
      data = new Blob([await this.zip.bytes(path)]);
    } catch {
      this.lose(this.labels.lossMissingFile, this.labels.lossMissingFileWhy, 1, name, "last");
      return;
    }
    const content = await this.bundle.file({ id: fileKey(path), name, data });
    if (!content) {
      this.lose(this.labels.lossKept, this.labels.lossKeptWhy, 1, name, "last");
      return;
    }
    this.block(parentId, type, { ...content, ...size });
  }

  /** Lines as paragraphs, what each shows right after it. */
  lines(parts, parentId) {
    return writeLines(parts, this.losses, (runs) => this.block(parentId, "paragraph", {}, runs), (shown) => this.images(shown, parentId));
  }

  async nodes(list, parentId) {
    for (const node of [...list]) await this.node(node, parentId);
  }

  async node(node, parentId) {
    if (node.nodeType === Node.TEXT_NODE) {
      const text = node.textContent?.trim();
      if (text) this.block(parentId, "paragraph", {}, [{ insert: text }]);
      return;
    }
    if (node.nodeType !== Node.ELEMENT_NODE) return;
    const element = node;
    const tag = element.tagName.toLowerCase();
    const classes = element.className && typeof element.className === "string" ? element.className : "";
    if (/^h[1-6]$/u.test(tag)) {
      const level = Number(tag[1]);
      const own = this.read(element).held();
      this.block(parentId, `heading_${Math.min(level, 4)}`, {}, own.runs);
      await this.images(own.shown, parentId);
      return this.lines(own.rest, parentId);
    }
    switch (tag) {
      case "p": return this.lines(this.read(element).parts(), parentId);
      case "ul": case "ol": return this.list(element, parentId, tag === "ol");
      case "pre": return this.code(element, parentId);
      case "blockquote": return this.box(element, parentId, "quote", {});
      case "hr": return void this.block(parentId, "divider", {});
      case "table": return this.table(element, parentId);
      case "img": return this.image(element, parentId);
      case "br": case "style": case "script": return;
    }
    if (tag === "div" || tag === "section") {
      if (/(^|\s)(code|preformatted)(\s|$)/u.test(classes) && element.querySelector("pre")) return this.code(element.querySelector("pre"), parentId);
      const panel = /confluence-information-macro-(information|tip|note|warning)/u.exec(classes);
      if (panel) return this.callout(element, parentId, PANELS[panel[1]]);
      if (/(^|\s)expand-container(\s|$)/u.test(classes)) return this.toggle(element, parentId);
      if (/(^|\s)panel(\s|$)/u.test(classes)) return this.callout(element, parentId, { icon: "📌", color: "gray_background" });
      if (/(^|\s)columnLayout(\s|$)/u.test(classes) && element.querySelectorAll(":scope > .cell").length > 1) {
        this.lose(this.labels.lossColumns, this.labels.lossColumnsWhy);
      }
      const macro = element.getAttribute("data-macro-name") ?? /(?:^|\s)([\w-]+)-macro(?:\s|$)/u.exec(classes)?.[1];
      if (macro && !LAYOUT.test(classes)) {
        this.lose(this.labels.lossMacro.replace("{{name}}", macro), this.labels.lossMacroWhy);
      }
      return this.nodes(element.childNodes, parentId);
    }
    // Inline content outside a paragraph is a paragraph of its own.
    return this.lines(this.read(element).parts(), parentId);
  }

  async images(shown, parentId) {
    for (const image of shown) await this.image(image, parentId);
  }

  /** Whether a picture is Confluence's own small sign rather than the page's. */
  ornament(element) {
    return /(^|\s)(emoticon|icon)(\s|$)/u.test(element.className || "");
  }

  async image(element, parentId) {
    if (this.ornament(element)) return;
    const src = element.getAttribute("data-image-src") ?? element.getAttribute("src") ?? "";
    if (/^https?:/iu.test(src)) {
      this.lose(this.labels.lossOutsideImage, this.labels.lossOutsideImageWhy, 1, src);
      this.block(parentId, "bookmark", { url: src });
      return;
    }
    const path = this.resolve(src);
    if (!path) return void this.lose(this.labels.lossMissingFile, this.labels.lossMissingFileWhy, 1, element.getAttribute("alt") ?? src, "last");
    const name = element.getAttribute("data-linked-resource-default-alias") ?? element.getAttribute("alt") ?? path.split("/").pop();
    // An attachment Leafen can't show as a picture comes as a file.
    const shown = /\.[^./]+$/u.test(name) ? name : `${name || "image"}${/\.[^./]+$/u.exec(path)?.[0] ?? ""}`;
    await this.fileBlock(parentId, ...(isPicture(shown) ? ["image", path, shown, drawnWidth(element.getAttribute("width"))] : ["file", path, shown]));
  }

  async list(element, parentId, numbered) {
    const tasks = /(^|\s)inline-task-list(\s|$)/u.test(element.className || "");
    for (const item of element.children) {
      if (item.tagName.toLowerCase() !== "li") continue;
      const own = element.ownerDocument.createElement("div");
      const nested = [];
      for (const child of item.childNodes) {
        if (child.nodeType === Node.ELEMENT_NODE && /^(ul|ol|div|table|pre|p)$/u.test(child.tagName.toLowerCase()) && child.tagName.toLowerCase() !== "p") nested.push(child);
        else own.appendChild(child.cloneNode(true));
      }
      const { runs, shown, rest } = this.read(own).held();
      const id = tasks
        ? this.block(parentId, "to_do", { checked: /(^|\s)checked(\s|$)/u.test(item.className || "") }, runs)
        : this.block(parentId, numbered ? "numbered_list_item" : "bulleted_list_item", {}, runs);
      await this.images(shown, id);
      await this.lines(rest, id);
      for (const child of nested) await this.node(child, id);
    }
  }

  code(element, parentId) {
    const params = element.getAttribute("data-syntaxhighlighter-params") ?? "";
    const brush = /brush:\s*([\w#+-]+)/u.exec(params)?.[1]?.toLowerCase() ?? "plain";
    const text = (element.textContent ?? "").replace(/\n$/u, "");
    this.block(parentId, "code", { language: codeLanguage(brush) }, text ? [{ insert: text }] : []);
  }

  /** A box's first line, the box's own words, and what stands in it after. */
  opening(element) {
    const nodes = [...element.childNodes].filter((node) => node.nodeType === Node.ELEMENT_NODE || node.textContent?.trim());
    // A box's own sign and empty lines before its words aren't its first line.
    while (nodes.length && !nodes[0].textContent?.trim() && !nodes[0].matches?.("img, hr, table") && !nodes[0].querySelector?.("img")) nodes.shift();
    if (nodes[0]?.nodeName === "P") return { line: nodes[0], rest: nodes.slice(1) };
    const block = nodes.findIndex((node) => /^(P|DIV|SECTION|UL|OL|TABLE|PRE|BLOCKQUOTE|HR|H[1-6])$/u.test(node.nodeName));
    const words = block < 0 ? nodes : nodes.slice(0, block);
    const line = element.ownerDocument.createElement("p");
    line.append(...words.map((node) => node.cloneNode(true)));
    return { line, rest: nodes.slice(words.length) };
  }

  async box(element, parentId, type, content) {
    const { line, rest } = this.opening(element);
    const own = this.read(line).held();
    const id = this.block(parentId, type, content, own.runs);
    await this.images(own.shown, id);
    await this.lines(own.rest, id);
    await this.nodes(rest, id);
  }

  async callout(element, parentId, style) {
    const title = element.querySelector(":scope > .title, :scope > .panelHeader, :scope > p.title")?.textContent?.trim();
    const body = element.querySelector(".confluence-information-macro-body, .panelContent") ?? element;
    const content = { icon: style.icon, iconType: "emoji", color: style.color };
    if (title) {
      const id = this.block(parentId, "callout", content, [{ insert: title, attributes: { bold: true } }]);
      await this.nodes(body.childNodes, id);
      return;
    }
    await this.box(body, parentId, "callout", content);
  }

  async toggle(element, parentId) {
    const title = element.querySelector(".expand-control-text")?.textContent?.trim() || this.labels.expand;
    const id = this.block(parentId, "toggle", {}, [{ insert: title }]);
    const body = element.querySelector(".expand-content");
    if (body) await this.nodes(body.childNodes, id);
  }

  async table(element, parentId) {
    const rows = [...element.querySelectorAll(":scope > tbody > tr, :scope > thead > tr, :scope > tr")];
    if (rows.length === 0) return;
    const width = Math.max(...rows.map((row) => row.children.length));
    const header = [...rows[0].children].every((cell) => cell.tagName.toLowerCase() === "th");
    const sideHeader = rows.length > 1 && rows.slice(1).every((row) => row.children[0]?.tagName.toLowerCase() === "th");
    const id = this.block(parentId, "table", { tableWidth: width, hasColumnHeader: header, hasRowHeader: sideHeader });
    const shown = [];
    let blocks = 0;
    for (const row of rows) {
      const cells = [...row.children].map((cell) => {
        const parts = cellParts(cell, "img");
        shown.push(...parts.shown);
        blocks += parts.blocks;
        return cellSpans(this.read(cellLines(cell)).runs());
      });
      while (cells.length < width) cells.push([]);
      this.block(id, "table_row", { cells });
    }
    // A cell holds words alone: its lists' and codes' stay as lines, and what it showed stands right after the table.
    if (blocks) this.lose(this.labels.lossCellBlocks, this.labels.lossCellBlocksWhy, blocks, [], id);
    const pictures = shown.filter((part) => part.nodeName.toLowerCase() !== "table" && !this.ornament(part));
    if (pictures.length) {
      this.lose(this.labels.lossCellFiles, this.labels.lossCellFilesWhy, pictures.length,
        pictures.map((part) => part.getAttribute("data-linked-resource-default-alias") ?? part.getAttribute("alt") ?? ""), id);
    }
    await this.nodes(shown, parentId);
  }

  /** An element's words, each with its formatting, and the pictures its lines show (line-runs.js). */
  read(element) {
    const lines = new LineRuns(this.losses);
    const add = (insert, attributes) => lines.add(insert, attributes);
    const show = (pictures) => { for (const picture of pictures) if (!this.ornament(picture)) lines.show(picture); };
    const walk = (node, marks) => {
      if (node.nodeType === Node.TEXT_NODE) {
        add((node.textContent ?? "").replace(/\s+/gu, " "), marks);
        return;
      }
      if (node.nodeType !== Node.ELEMENT_NODE) return;
      const tag = node.tagName.toLowerCase();
      const classes = node.className && typeof node.className === "string" ? node.className : "";
      if (tag === "br") { add("\n", marks); return; }
      if (tag === "img") { show([node]); return; }
      if (tag === "style" || tag === "script") return;
      // What is read as one thing, or not here, still shows its pictures.
      if (/^(ul|ol|table|pre)$/u.test(tag)) { show(node.querySelectorAll("img")); return; }
      if (/(^|\s)(user-mention|confluence-userlink)(\s|$)/u.test(classes)) {
        add(`@${(node.textContent ?? "").trim().replace(/^@/u, "")}`, marks);
        this.lose(this.labels.lossMention, this.labels.lossMentionWhy, 1, node.textContent ?? "");
        show(node.querySelectorAll("img"));
        return;
      }
      // A macro inside text — the API's storage format puts some there — keeps its words.
      const macro = node.getAttribute("data-macro-name");
      if (macro) {
        this.lose(this.labels.lossMacro.replace("{{name}}", macro), this.labels.lossMacroWhy);
        for (const child of node.childNodes) walk(child, marks);
        return;
      }
      if (/(^|\s)status-macro(\s|$)/u.test(classes)) {
        add(`[${(node.textContent ?? "").trim()}]`, { ...marks, bold: true });
        this.lose(this.labels.lossStatus, this.labels.lossStatusWhy, 1, node.textContent ?? "");
        show(node.querySelectorAll("img"));
        return;
      }
      const next = { ...marks };
      if (tag === "strong" || tag === "b") next.bold = true;
      if (tag === "em" || tag === "i") next.italic = true;
      if (tag === "u") next.underline = true;
      if (tag === "s" || tag === "del" || tag === "strike") next.strikethrough = true;
      if (tag === "code" || tag === "tt" || tag === "kbd") next.code = true;
      if (tag === "a") {
        const href = node.getAttribute("href") ?? "";
        const target = this.pages.get(linkedPath(href.split("#")[0]));
        if (target) {
          const words = (node.textContent ?? "").trim();
          // A link shown by words of its own keeps them, the page's mention
          // after them, as a mention shows the page's title.
          if (words && target.title && words.toLowerCase() !== target.title.trim().toLowerCase()) {
            add(words, marks);
            add(" (", marks);
            add(target.title, { mention: "page", pageId: target.id });
            add(")", marks);
          } else add(words || target.title, { mention: "page", pageId: target.id });
          show(node.querySelectorAll("img"));
          return;
        }
        if (/(^|\s)createlink(\s|$)/u.test(classes)) this.lose(this.labels.lossMissingPage, this.labels.lossMissingPageWhy, 1, node.textContent ?? "");
        else if (/^(https?|mailto):/iu.test(href)) next.link = href;
      }
      for (const child of node.childNodes) walk(child, next);
    };
    walk(element, {});
    return lines;
  }
}
