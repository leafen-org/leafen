// What the composer holds, as Slack sends it: rich text blocks (Slack's
// rich_text: sections, lists, quotes, preformatted code, headings and
// dividers, their words bold, italic, struck, underlined or code, links and
// people among them) and the same in Slack's text format for readers that
// show text alone.
import { channelPicks } from "./sidebar";
import { wordsIn } from "./simpleLink";
import { emojiChar, ownEmojiPicture } from "./emoji";
import { handleOf } from "./usergroups";

export type Style = { bold?: true; italic?: true; strike?: true; underline?: true; code?: true };
export type Inline =
  | { type: "text"; text: string; style?: Style }
  | { type: "link"; url: string; text?: string; style?: Style }
  | { type: "user"; user_id: string }
  | { type: "broadcast"; range: string }
  | { type: "usergroup"; usergroup_id: string }
  | { type: "channel"; channel_id: string }
  | { type: "emoji"; name: string; skin_tone?: number }
  // A value a workflow puts in its message as it runs.
  | { type: "variable"; name: string; label?: string; style?: Style };
export type Section = { type: "rich_text_section"; elements: Inline[] };
export type RichElement =
  | Section
  | { type: "rich_text_list"; style: "bullet" | "ordered"; indent: number; offset?: number; elements: Section[] }
  | { type: "rich_text_quote"; elements: Inline[] }
  | { type: "rich_text_preformatted"; elements: Inline[] }
  | { type: "rich_text_header"; level: number; elements: Inline[] }
  | { type: "rich_text_divider" };
export type RichBlock = { type: "rich_text"; elements: RichElement[] };

const INLINE_STYLE: Record<string, keyof Style> = { b: "bold", strong: "bold", i: "italic", em: "italic", s: "strike", strike: "strike", del: "strike", u: "underline", code: "code" };

// The words of a text, with the @names picked from the list as people.
function words(text: string, style: Style, picked: Record<string, string>): Inline[] {
  const names = Object.keys(picked).sort((a, b) => b.length - a.length);
  const out: Inline[] = [];
  let rest = text;
  while (rest) {
    let at = -1;
    let found = "";
    for (const name of names) {
      // A channel picked is "#name" itself; anyone else is named after "@".
      const index = rest.indexOf(name.startsWith("#") ? name : `@${name}`);
      if (index >= 0 && (at < 0 || index < at)) {
        at = index;
        found = name;
      }
    }
    if (at < 0) {
      out.push(...linkedWords(rest, style));
      break;
    }
    if (at > 0) out.push(...linkedWords(rest.slice(0, at), style));
    const token = picked[found];
    const person = /^<@([^>]+)>$/.exec(token);
    const everyone = /^<!([^>^]+)>$/.exec(token);
    const group = /^<!subteam\^([^>|]+)(?:\|[^>]*)?>$/.exec(token);
    const channel = /^<#([^>|]+)>$/.exec(token);
    if (channel) out.push({ type: "channel", channel_id: channel[1]! });
    else if (group) out.push({ type: "usergroup", usergroup_id: group[1] });
    else if (person) out.push({ type: "user", user_id: person[1] });
    else if (everyone) out.push({ type: "broadcast", range: everyone[1] });
    rest = rest.slice(at + found.length + (found.startsWith("#") ? 0 : 1));
  }
  return out;
}

function text_(text: string, style: Style): Inline {
  return Object.keys(style).length > 0 ? { type: "text", text, style: { ...style } } : { type: "text", text };
}

// An address typed or pasted as words: http(s)://…, or www.… (which opens
// over http, as Slack's), up to a space, its end's stops and an unopened
// closing bracket left as words.
const TYPED_LINK = /\b(?:https?:\/\/|www\.)[^\s<>"]+/gi;

function trimmedLink(found: string): string {
  let url = found.replace(/[.,;:!?'"]+$/, "");
  for (const [open, close] of [["(", ")"], ["[", "]"]] as const) {
    while (url.endsWith(close) && url.split(open).length < url.split(close).length) url = url.slice(0, -1);
  }
  return url;
}

// What Slack's text keeps as written: a code block (to the end where it
// isn't closed, as it is drawn), code in a line, what is between < and >.
const KEPT_AS_WRITTEN = /```[\s\S]*?(?:```|$)|`[^`\n]+`|<[^<>\n]*>/g;

function typedLinkOf(found: string): string {
  for (const sign of ["&lt;", "&gt;"]) {
    const at = found.indexOf(sign);
    if (at >= 0) return typedLinkOf(found.slice(0, at)) + found.slice(at);
  }
  const url = trimmedLink(found);
  if (url.length < 8) return found;
  const rest = found.slice(url.length);
  return /^www\./i.test(url) ? `<http://${url}|${url}>${rest}` : `<${url}>${rest}`;
}

/** Slack's text with the addresses written in it as words made links, as
 * Slack draws an app's words that aren't asked to be kept verbatim — the
 * server makes a message's own text so as it is sent (typed_links.go). */
export function linkTyped(text: string): string {
  let out = "";
  let from = 0;
  for (const kept of [...text.matchAll(KEPT_AS_WRITTEN), null]) {
    const at = kept ? kept.index : text.length;
    out += text.slice(from, at).replace(TYPED_LINK, typedLinkOf);
    if (!kept) break;
    out += kept[0];
    from = at + kept[0].length;
  }
  return out;
}

// A run of words with the addresses in it made links, as Slack's composer
// sends them; in code they stay words.
function linkedWords(text: string, style: Style): Inline[] {
  if (style.code) return [text_(text, style)];
  const out: Inline[] = [];
  let from = 0;
  for (const match of text.matchAll(TYPED_LINK)) {
    const url = trimmedLink(match[0]);
    if (!url || url.length < 8) continue;
    if (match.index > from) out.push(text_(text.slice(from, match.index), style));
    const href = /^www\./i.test(url) ? `http://${url}` : url;
    out.push(Object.keys(style).length > 0 ? { type: "link", url: href, ...(href !== url ? { text: url } : {}), style: { ...style } } : { type: "link", url: href, ...(href !== url ? { text: url } : {}) });
    from = match.index + url.length;
  }
  if (from < text.length) out.push(text_(text.slice(from), style));
  return out;
}

// A run of inline nodes as Slack's inline elements, adjacent words of one
// style joined.
function inline(nodes: Iterable<Node>, style: Style, picked: Record<string, string>): Inline[] {
  const out: Inline[] = [];
  for (const node of nodes) {
    if (node.nodeType === Node.TEXT_NODE) {
      out.push(...words((node.textContent ?? "").replace(/​/g, ""), style, picked));
      continue;
    }
    if (!(node instanceof HTMLElement)) continue;
    const tag = node.tagName.toLowerCase();
    if (tag === "br") {
      out.push(text_("\n", style));
    } else if (tag === "span" && node.dataset.emoji) {
      // A skin tone rides on the name in the composer ("wave::skin-tone-3"), on its own in Slack's element.
      const [name, skin] = node.dataset.emoji.split("::skin-tone-");
      out.push({ type: "emoji", name, ...(skin ? { skin_tone: Number(skin) } : {}) });
    } else if (tag === "span" && node.dataset.variable) {
      out.push({ type: "variable", name: node.dataset.variable, label: (node.textContent ?? "").replace(/^\{\} /, ""), ...(Object.keys(style).length ? { style: { ...style } } : {}) });
    } else if (tag === "a" && node.dataset.simple) {
      // A pasted link's chip says the address short; it is sent as the address.
      out.push({ type: "link", url: node.getAttribute("href") ?? "", ...(Object.keys(style).length ? { style: { ...style } } : {}) });
    } else if (tag === "a" && node.getAttribute("href")) {
      const label = node.textContent ?? "";
      const url = node.getAttribute("href") ?? "";
      out.push({ type: "link", url, ...(label && label !== url ? { text: label } : {}), ...(Object.keys(style).length ? { style: { ...style } } : {}) });
    } else {
      const added = INLINE_STYLE[tag];
      const next = added ? { ...style, [added]: true as const } : style;
      if (tag === "span" && node.style.fontWeight === "bold") next.bold = true;
      out.push(...inline(node.childNodes, next, picked));
    }
  }
  const joined: Inline[] = [];
  for (const item of out) {
    const last = joined[joined.length - 1];
    if (item.type === "text" && last?.type === "text" && JSON.stringify(last.style ?? {}) === JSON.stringify(item.style ?? {})) {
      joined[joined.length - 1] = { ...last, text: last.text + item.text };
    } else if (!(item.type === "text" && item.text === "")) {
      joined.push(item);
    }
  }
  return joined;
}

// Inline elements without the empty lines at their start and end.
function trimLines(elements: Inline[]): Inline[] {
  const out = [...elements];
  const edge = (at: number, end: boolean) => {
    const item = out[at];
    if (item?.type !== "text") return false;
    const text = end ? item.text.replace(/\n+$/, "") : item.text.replace(/^\n+/, "");
    if (text) out[at] = { ...item, text };
    else out.splice(at, 1);
    return !text;
  };
  while (out.length > 0 && edge(out.length - 1, true));
  while (out.length > 0 && edge(0, false));
  return out;
}

// The box's lines as rich text elements: side-by-side plain lines one
// section, quote lines one quote, code lines one code block, list lines one
// list; each heading and divider its own. A line's kind is its data-kind
// (the composer's line model); words outside a line are a plain line.
export function fromEditor(box: HTMLElement, picked: Record<string, string>): RichElement[] {
  type Line = { kind: string; node: Node; indent: number };
  const lines: Line[] = [...box.childNodes].map((node) => ({
    kind: (node instanceof HTMLElement && node.dataset.kind) || "p",
    node,
    indent: node instanceof HTMLElement ? Number(node.dataset.indent ?? 0) || 0 : 0,
  }));
  const content = (node: Node) => (node instanceof HTMLElement ? node.childNodes : [node]);
  const joined = (group: Line[]) => {
    const out: Inline[] = [];
    group.forEach((line, index) => {
      if (index > 0) out.push({ type: "text", text: "\n" });
      out.push(...inline(content(line.node), {}, picked));
    });
    return trimLines(inline([], {}, picked).concat(out));
  };
  const elements: RichElement[] = [];
  // How many items each level of a numbered list has had so far, so a list
  // a deeper one interrupted goes on counting (Slack's offset).
  const counted: number[] = [];
  for (let at = 0; at < lines.length; ) {
    const kind = lines[at].kind;
    const indent = lines[at].indent;
    const listed = kind === "bullet" || kind === "ordered";
    let end = at + 1;
    const groups = kind === "p" || kind === "quote" || kind === "pre" || listed;
    while (groups && end < lines.length && lines[end].kind === kind && (!listed || lines[end].indent === indent)) end++;
    const group = lines.slice(at, end);
    at = end;
    if (!listed) counted.length = 0;
    if (kind === "divider") elements.push({ type: "rich_text_divider" });
    else if (kind === "h1" || kind === "h2" || kind === "h3") elements.push({ type: "rich_text_header", level: Number(kind[1]), elements: joined(group) });
    else if (kind === "quote") elements.push({ type: "rich_text_quote", elements: joined(group) });
    else if (kind === "pre") {
      const text = group.map((line) => wordsIn(line.node)).join("\n").replace(/\n+$/, "");
      elements.push({ type: "rich_text_preformatted", elements: [{ type: "text", text }] });
    } else if (kind === "bullet" || kind === "ordered") {
      const items = group.map((line) => ({ type: "rich_text_section" as const, elements: trimLines(inline(content(line.node), {}, picked)) })).filter((item) => item.elements.length > 0);
      counted.length = indent + 1;
      const offset = kind === "ordered" ? (counted[indent] ?? 0) : 0;
      counted[indent] = kind === "ordered" ? offset + items.length : 0;
      if (items.length > 0) {
        elements.push({ type: "rich_text_list", style: kind === "ordered" ? "ordered" : "bullet", indent, ...(offset ? { offset } : {}), elements: items });
      }
    } else elements.push({ type: "rich_text_section", elements: joined(group) });
  }
  return elements.filter((element) => !("elements" in element) || element.elements.length > 0);
}

/** A message without the spaces it begins with, as Slack's sent message has none. */
export function trimmedStart(elements: RichElement[]): RichElement[] {
  const [first, ...rest] = elements;
  if (first?.type !== "rich_text_section") return elements;
  const [lead, ...after] = first.elements;
  if (lead?.type !== "text") return elements;
  const text = lead.text.replace(/^[ \t\u00a0]+/, "");
  return [{ ...first, elements: text ? [{ ...lead, text }, ...after] : after }, ...rest];
}

function escape(text: string): string {
  return text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}

// Inline elements in Slack's text format.
function mrkdwn(elements: Inline[]): string {
  return elements
    .map((element) => {
      if (element.type === "user") return `<@${element.user_id}>`;
      if (element.type === "broadcast") return `<!${element.range}>`;
      if (element.type === "usergroup") return `<!subteam^${element.usergroup_id}|@${handleOf(element.usergroup_id)}>`;
      if (element.type === "channel") return `<#${element.channel_id}>`;
      if (element.type === "emoji") return `:${toned(element)}:`;
      if (element.type === "variable") return `{{${element.name}}}`;
      if (element.type === "link") return element.text ? `<${element.url}|${escape(element.text)}>` : `<${element.url}>`;
      let text = escape(element.text);
      const style = element.style ?? {};
      if (style.code) text = `\`${text}\``;
      if (style.bold) text = `*${text}*`;
      if (style.italic) text = `_${text}_`;
      if (style.strike) text = `~${text}~`;
      return text;
    })
    .join("");
}

/** The same message in Slack's text format, for readers of text alone. */
export function toText(elements: RichElement[]): string {
  return elements
    .map((element) => {
      switch (element.type) {
        case "rich_text_section":
        case "rich_text_header":
          return mrkdwn(element.elements);
        case "rich_text_quote":
          return mrkdwn(element.elements)
            .split("\n")
            .map((line) => `&gt; ${line}`)
            .join("\n");
        case "rich_text_preformatted":
          return "```" + mrkdwn(element.elements.map((item) => (item.type === "text" ? { type: "text" as const, text: item.text } : item))) + "```";
        case "rich_text_list":
          return element.elements
            .map((item, index) => {
              const mark = element.style === "ordered" ? `${(element.offset ?? 0) + index + 1}.` : ["•", "◦", "▪"][element.indent % 3];
              return `${"    ".repeat(element.indent)}${mark} ${mrkdwn(item.elements)}`;
            })
            .join("\n");
        case "rich_text_divider":
          return "---";
      }
    })
    .join("\n");
}

/** A message's rich text blocks, when it has them. */
export function richBlocks(blocks: unknown): RichBlock[] {
  return Array.isArray(blocks) ? (blocks.filter((block) => block && typeof block === "object" && block.type === "rich_text") as RichBlock[]) : [];
}

function escapeHTML(text: string): string {
  return text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}

/** An emoji element's Slack name with its skin tone ("wave::skin-tone-3"). */
export function toned(element: { name: string; skin_tone?: number }): string {
  return element.skin_tone && element.skin_tone > 1 ? `${element.name}::skin-tone-${element.skin_tone}` : element.name;
}

/** An emoji in the composer: its character, its name kept for sending. */
export function emojiSpan(name: string): string {
  const picture = ownEmojiPicture(name);
  const char = picture ? `<img class="m-own-emoji" src="${escapeHTML(picture)}" alt=":${escapeHTML(name)}:">` : (emojiChar(name) ?? `:${escapeHTML(name)}:`);
  return `<span data-emoji="${escapeHTML(name)}" contenteditable="false">${char}</span>`;
}

/** A workflow's value in a box: a chip with its name, gone as one. */
export function variableSpan(name: string, label: string): string {
  return `<span class="m-var" data-variable="${escapeHTML(name)}" contenteditable="false">{} ${escapeHTML(label)}</span>`;
}

/** Rich text elements back in the composer's lines (a draft brought back):
 * its HTML, and the people it names as the @names the composer picks. */
// A link in the box: one that says its own address is that address, as it was
// typed — changed, it is another address —; one named otherwise keeps where
// it goes under its name.
function linkHTML(link: Extract<Inline, { type: "link" }>): string {
  const said = link.text || link.url;
  const typed = linkedWords(said, {});
  const same = typed.length === 1 && typed[0]!.type === "link" && typed[0]!.url === link.url;
  return same ? escapeHTML(said) : `<a href="${escapeHTML(link.url)}">${escapeHTML(said)}</a>`;
}

export function toEditor(elements: RichElement[], names: Record<string, string>): { html: string; picked: Record<string, string> } {
  const picked: Record<string, string> = {};
  const inlineHTML = (items: Inline[]) =>
    items
      .map((item) => {
        if (item.type === "user") {
          const name = names[item.user_id] ?? item.user_id;
          picked[name] = `<@${item.user_id}>`;
          return escapeHTML(`@${name}`);
        }
        if (item.type === "broadcast") {
          picked[item.range] = `<!${item.range}>`;
          return escapeHTML(`@${item.range}`);
        }
        if (item.type === "usergroup") {
          const handle = handleOf(item.usergroup_id);
          picked[handle] = `<!subteam^${item.usergroup_id}>`;
          return escapeHTML(`@${handle}`);
        }
        if (item.type === "channel") {
          const name = `#${channelPicks().find((one) => one.id === item.channel_id)?.name ?? item.channel_id}`;
          picked[name] = `<#${item.channel_id}>`;
          return escapeHTML(name);
        }
        if (item.type === "emoji") return emojiSpan(toned(item));
        let html = item.type === "variable" ? variableSpan(item.name, item.label ?? item.name) : item.type === "link" ? linkHTML(item) : escapeHTML(item.text);
        const style = item.style ?? {};
        if (style.code) html = `<code>${html}</code>`;
        if (style.underline) html = `<u>${html}</u>`;
        if (style.strike) html = `<s>${html}</s>`;
        if (style.italic) html = `<i>${html}</i>`;
        if (style.bold) html = `<b>${html}</b>`;
        return html;
      })
      .join("");
  const line = (kind: string, html: string, indent = 0) =>
    `<div data-kind="${kind}"${indent ? ` data-indent="${indent}" style="--indent: ${indent}"` : ""}>${html || "<br>"}</div>`;
  const lines = (kind: string, items: Inline[]) => inlineHTML(items).split("\n").map((part) => line(kind, part));
  const html = elements
    .flatMap((element) => {
      switch (element.type) {
        case "rich_text_section":
          return lines("p", element.elements);
        case "rich_text_header":
          return [line(`h${element.level}`, inlineHTML(element.elements))];
        case "rich_text_quote":
          return lines("quote", element.elements);
        case "rich_text_preformatted":
          return lines("pre", element.elements);
        case "rich_text_list":
          return element.elements.map((item) => line(element.style === "ordered" ? "ordered" : "bullet", inlineHTML(item.elements), element.indent ?? 0));
        case "rich_text_divider":
          return ['<div data-kind="divider" contenteditable="false"></div>'];
      }
    })
    .join("");
  return { html, picked };
}
