// The search box's words, with the operators a search is written with: owner:,
// creator:, from:, to:, sharedwith:, with:, type:, before:, after:, createdbefore:,
// createdafter:, title:, is:starred, is:trashed, is:unorganized, parent:,
// source:domain, approval:, followup:, pendingowner: — -word, and the rest, a
// phrase in double quotes whole. The search's window and its chips read the
// conditions out of the words and write them back, so what is shown, what is typed
// and what the address says are one search.
import { FOLDER, quoted } from "../api";
import { t, type MessageKey } from "../i18n";
import { askTerms, readAsk, writeAsk, type LabelAsk } from "../labels/asks";

/** Where a search looks: all, My Drive, what is shared with the person, what the whole organization sees, or a folder. */
export type Place = "mine" | "shared" | "organization" | { id: string };

/**
 * Someone an item is asked for by: whom — by their address, by their account
 * where they have none to show, or a group by "group:" and its ID — and as what — its owner, one
 * it is shared with, or either.
 */
/** Who: one person, or the organization, people outside it, or anyone with the link ("public", by the operator only). */
export type Sharer = { who: "me" | "organization" | "outside" | "public" | { id: string }; as?: "owner" | "shared" | "creator" };

export type Search = {
  words: string;
  /** Found in the item's name alone, as it is written after title:, in quotes or not. */
  title?: string;
  type?: string;
  people?: Sharer[];
  /** What others own. */
  notMine?: boolean;
  place?: Place;
  starred?: boolean;
  trashed?: boolean;
  /** Days, YYYY-MM-DD: from the first on, before the second. */
  after?: string;
  before?: string;
  awaiting?: boolean;
  requested?: boolean;
  /** What follows up on the person: any, suggestions, or comments given to them as tasks. */
  followup?: Followup;
  /** What waits for the person to take its ownership. */
  pending?: boolean;
  /** The labels a file carries, and what their fields say. */
  labels?: LabelAsk[];
};

/** `actionitems` is what a person types for the comments given to them, `assignedcomments` what a chip or the window writes. */
export const followups = ["any", "suggestions", "actionitems", "assignedcomments"] as const;
export type Followup = (typeof followups)[number];

/** The kinds offered; an online editor's document, spreadsheet and presentation are read too, where
   typed. */
export const searchKinds = ["folder", "word", "excel", "powerpoint", "hangul", "markdown", "html", "image", "pdf", "video", "archive", "audio", "shortcut"] as const;

/** A kind's name as chips and the window show it. */
export function kindName(kind: string): string {
  return t((["word", "excel", "powerpoint", "hangul"].includes(kind) ? `type.${kind}` : `advanced.type.${kind}`) as MessageKey);
}

const kindTerms: Record<string, string> = {
  folder: `mimeType = ${quoted(FOLDER)}`,
  word: "(mimeType contains 'wordprocessingml' or mimeType = 'application/msword')",
  excel: "(mimeType contains 'spreadsheetml' or mimeType = 'application/vnd.ms-excel' or mimeType = 'text/csv')",
  powerpoint: "(mimeType contains 'presentationml' or mimeType = 'application/vnd.ms-powerpoint')",
  hangul: "mimeType contains 'hwp'",
  document: "(mimeType contains 'wordprocessingml' or mimeType = 'application/msword' or mimeType contains 'hwp')",
  spreadsheet: "(mimeType contains 'spreadsheetml' or mimeType = 'application/vnd.ms-excel' or mimeType = 'text/csv')",
  presentation: "(mimeType contains 'presentationml' or mimeType = 'application/vnd.ms-powerpoint')",
  pdf: "mimeType = 'application/pdf'",
  image: "mimeType contains 'image/'",
  video: "mimeType contains 'video/'",
  audio: "mimeType contains 'audio/'",
  archive: "(mimeType contains 'zip' or mimeType contains 'x-7z' or mimeType contains 'x-tar')",
  shortcut: "mimeType = 'application/vnd.google-apps.shortcut'",
  markdown: "mimeType = 'text/markdown'",
  html: "mimeType = 'text/html'",
};

const part = /(-?\w+:"[^"]*"|"[^"]*"|\S+)/g;

function read(piece: string): [string, string] {
  const at = piece.indexOf(":");
  return at > 0 ? [piece.slice(0, at).toLowerCase(), piece.slice(at + 1).replace(/^"|"$/g, "")] : ["", piece];
}

/** The conditions a search's words say that the window and the chips show; `rest` the others, as typed. */
export function parseSearch(text: string, rootId: string): Search & { rest: string[] } {
  const search: Search & { rest: string[] } = { words: "", rest: [] };
  const words: string[] = [];
  const person = (raw: string, as?: Sharer["as"]) => (search.people = [...(search.people ?? []), { who: raw === "me" ? "me" : { id: raw }, as }]);
  for (const piece of text.match(part) ?? []) {
    const [name, raw] = read(piece);
    const label = readAsk(piece);
    if (label) (search.labels ??= []).push(label);
    else if (name === "-owner" && raw === "me") search.notMine = true;
    else if (name === "owner") person(raw, "owner");
    else if (name === "creator") person(raw, "creator");
    else if (name === "with") person(raw);
    else if (name === "sharedwith" && ["external", "organization", "public"].includes(raw)) search.people = [...(search.people ?? []), { who: raw === "external" ? "outside" : (raw as "organization" | "public") }];
    else if (name === "sharedwith") person(raw, "shared");
    else if (name === "type" && kindTerms[raw.toLowerCase()]) search.type = raw.toLowerCase();
    else if (name === "title") search.title = [search.title, piece.slice("title:".length)].filter(Boolean).join(" ");
    else if (name === "parent") search.place = raw === "sharedWithMe" ? "shared" : raw === "root" || raw === rootId ? "mine" : { id: raw };
    else if (name === "source" && raw === "domain") search.place = "organization";
    else if (name === "is" && raw === "starred") search.starred = true;
    else if (name === "is" && raw === "trashed") search.trashed = true;
    else if (name === "after") search.after = raw;
    else if (name === "before") search.before = raw;
    else if (name === "approval" && raw === "awaitingme") search.awaiting = true;
    else if (name === "approval" && raw === "requestedbyme") search.requested = true;
    else if (name === "followup" && (followups as readonly string[]).includes(raw)) search.followup = raw as Followup;
    else if (name === "pendingowner" && raw === "me") search.pending = true;
    else if (name && name !== piece.toLowerCase() && operators.has(name)) search.rest.push(piece);
    else words.push(piece);
  }
  search.words = words.join(" ");
  return search;
}

/** Operators no chip shows: these, and one with a value that means nothing. */
const operators = new Set(["from", "to", "pendingowner", "-owner", "app", "type", "source", "approval", "followup", "is", "createdbefore", "createdafter"]);

/** The words of a name searched for, without the quotes they may be written in. */
export const titleWords = (title: string) => title.replace(/"/g, "").trim();
const titled = (title: string) => `title:${/^("[^"]*"|[^\s"]+)$/.test(title) ? title : `"${titleWords(title)}"`}`;

/**
 * What a chip says of a search: its other words are the search box's. What is asked of names alone, a follow-up with no
 * chip of its own or typed by its name, and the operators with no chip stay in the box as they are written.
 */
const inChips = (piece: string, rootId: string) => {
  const { words, rest, title, followup } = parseSearch(piece, rootId);
  return !words && !rest.length && !title && followup !== "any" && followup !== "actionitems";
};

/** A search as the box holds it: what its chips say, and the rest as its words, in the order they are written. */
export function boxed(text: string, rootId: string): Search {
  const { rest: _rest, title: _title, followup, ...chips } = parseSearch(text, rootId);
  return {
    ...chips, words: (text.match(part) ?? []).filter((piece) => !inChips(piece, rootId)).join(" "),
    followup: followup === "suggestions" || followup === "assignedcomments" ? followup : undefined,
  };
}

/** The search a chip made last: its Title only stays with the chip, its words alone in the box. */
let chosen = "";
export const chipMade = (text: string) => (chosen = text);
/** The words the box says of a search only names of which a chip has just asked, else none. */
export function namedByChip(text: string, rootId: string): string {
  const { title, words, rest } = parseSearch(text, rootId);
  return text === chosen && title && !words && !rest.length ? titleWords(title) : "";
}

/** A search as the search box and the address write it. */
export function writeSearch(search: Search & { rest?: string[] }, rootId: string): string {
  const parts = [...(search.rest ?? [])];
  const say = (name: string, value: string) => parts.push(`${name}:${/\s/.test(value) ? `"${value}"` : value}`);
  if (search.type) say("type", search.type);
  if (search.notMine) parts.push("-owner:me");
  for (const { who, as } of search.people ?? []) {
    if (who === "organization" || who === "outside" || who === "public") parts.push(`sharedwith:${who === "outside" ? "external" : who}`);
    else say(as === "shared" ? "sharedwith" : (as ?? "with"), who === "me" ? who : who.id);
  }
  if (search.title) parts.push(titled(search.title));
  if (search.place === "organization") parts.push("source:domain");
  else if (search.place) say("parent", search.place === "mine" ? rootId : search.place === "shared" ? "sharedWithMe" : search.place.id);
  if (search.trashed) parts.push("is:trashed");
  if (search.starred) parts.push("is:starred");
  if (search.after) say("after", search.after);
  if (search.before) say("before", search.before);
  if (search.awaiting) parts.push("approval:awaitingme");
  if (search.requested) parts.push("approval:requestedbyme");
  if (search.followup) parts.push(`followup:${search.followup}`);
  if (search.pending) parts.push("pendingowner:me");
  parts.push(...(search.labels ?? []).map(writeAsk));
  if (search.words.trim()) parts.push(search.words.trim());
  return parts.join(" ");
}

/** A day as the person has it, from its first moment. */
const dayStart = (day: string) => (/^\d{4}-\d{2}-\d{2}$/.test(day) ? new Date(`${day}T00:00:00`).toISOString() : day);

/** The day so many days from today, YYYY-MM-DD, as the person's calendar has it. */
export function dayFromToday(days: number): string {
  const day = new Date();
  day.setDate(day.getDate() + days);
  return `${day.getFullYear()}-${String(day.getMonth() + 1).padStart(2, "0")}-${String(day.getDate()).padStart(2, "0")}`;
}

/** What the whole organization opens, found by it or with the link alone. */
const openToAll = "(visibility = 'domainCanFind' or visibility = 'domainWithLink')";

/** A search with all it asks but its words let go. */
export const wordsOf = (search: Search): Search => ({ words: [search.title && titleWords(search.title), search.words].filter(Boolean).join(" ") });

/** Whether a search asks anything but words that a chip says; any follow-up has none. */
export const asksMore = (search: Search) =>
  Object.entries(search).some(([name, value]) => name !== "words" && name !== "rest" && !(name === "followup" && value === "any") && value !== undefined && value !== false && !(Array.isArray(value) && !value.length));

/** No item's: what an operator with a value that means nothing finds. */
const nothing = ["trashed = true", "trashed = false"];

/** A search's words as q terms for files.list; the trash is left out unless asked. */
export function searchTerms(text: string, terms: string[]): string[] {
  const found: string[] = [];
  const words: string[] = [];
  const person = (value: string) => quoted(value);
  for (const piece of text.match(part) ?? []) {
    const label = readAsk(piece);
    if (label) {
      found.push(...askTerms(label));
      continue;
    }
    const [name, raw] = read(piece);
    switch (name) {
      case "-owner":
        found.push(`not ${person(raw)} in owners`);
        break;
      case "owner":
      case "creator":
        found.push(`${person(raw)} in owners`);
        break;
      case "from":
        // Shared straight by them with the person, whoever owns it; from:me, what the person shared so with others.
        found.push(`${person(raw)} in sharedFrom`);
        break;
      case "to":
        // Shared straight by the person with them, not what reaches them through a folder; to:me, with the person.
        found.push(`${person(raw)} in sharedTo`);
        break;
      case "with":
        found.push(`${person(raw)} in readers`);
        break;
      case "sharedwith":
        if (raw === "external") found.push("sharedOutside = true");
        else if (raw === "organization") found.push(openToAll);
        else if (raw === "public") found.push("(visibility = 'anyoneCanFind' or visibility = 'anyoneWithLink')");
        else found.push(`${person(raw)} in readers`, `not ${person(raw)} in owners`);
        break;
      case "type":
        found.push(...(kindTerms[raw.toLowerCase()] ? [kindTerms[raw.toLowerCase()]] : nothing));
        break;
      case "before":
        found.push(`modifiedTime < ${quoted(dayStart(raw))}`);
        break;
      case "after":
        found.push(`modifiedTime >= ${quoted(dayStart(raw))}`);
        break;
      case "createdbefore":
        found.push(`createdTime < ${quoted(dayStart(raw))}`);
        break;
      case "createdafter":
        found.push(`createdTime >= ${quoted(dayStart(raw))}`);
        break;
      case "title":
        for (const word of raw.split(/\s+/).filter(Boolean)) found.push(`name contains ${quoted(word)}`);
        break;
      case "parent":
        found.push(raw === "sharedWithMe" ? "sharedWithMe" : `${quoted(raw)} in ancestors`);
        break;
      case "source":
        found.push(...(raw === "domain" ? [openToAll] : nothing));
        break;
      case "approval":
        found.push(...(raw === "awaitingme" ? ["awaitingMyApproval = true"] : raw === "requestedbyme" ? ["approvalRequestedByMe = true"] : nothing));
        break;
      case "followup":
        // What waits for the person: comments given to them, and edits suggested in files they may edit
        // (a Word file's tracked changes).
        found.push(...(raw === "actionitems" || raw === "assignedcomments" ? ["assignedToMe = true"] : raw === "suggestions" ? ["suggestions = true"]
          : raw === "any" ? ["(assignedToMe = true or suggestions = true)"] : nothing));
        break;
      case "is":
        // Unorganized: what went to its owner's My Drive as someone else took it out of their folder or deleted the folder,
        // and what the person owns in a folder they no longer see.
        if (raw === "trashed") terms[0] = "trashed = true";
        else found.push(...(raw === "starred" ? ["starred = true"] : raw === "unorganized" ? ["unorganized = true"] : nothing));
        break;
      case "pendingowner":
        // Ownership moves at once inside the organization: nothing ever waits
        // for a new owner to accept it.
        found.push(...nothing);
        break;
      case "app":
        // Which app a file opens with narrows nothing: a search with it lists everything.
        break;
      default:
        // -word leaves out what holds it.
        if (/^-[^-]/.test(piece)) found.push(`not fullText contains ${quoted(piece.slice(1))}`);
        else words.push(piece);
    }
  }
  if (words.length) found.push(`fullText contains ${quoted(words.join(" "))}`);
  return found;
}

const conditions = new Set([...operators, "owner", "creator", "with", "sharedwith", "before", "after", "title", "parent"]);
/** The words typed in a search apart from its conditions — its operators and what it leaves out —, by which files are offered as it is typed. */
export function wordsApart(text: string): { words: string[]; conditions: string } {
  const pieces = text.match(part) ?? [];
  const asks = (piece: string) => /^-[^-]/.test(piece) || conditions.has(read(piece)[0]) || readAsk(piece) !== null;
  return { words: pieces.filter((piece) => !asks(piece)), conditions: pieces.filter(asks).join(" ") };
}

/** The operators whose value is a person or a group. */
const ofPeople = new Set(["owner", "-owner", "creator", "with", "sharedwith", "from", "to"]);
/** Someone held by their account, or a group by its ID, as those with no address to show are: nothing a person reads. */
const byID = /^(?:group:.+|[a-z0-9]{15})$/;

/** Those a search's words hold by an ID alone, for their names. */
export const heldByID = (text: string): string[] =>
  (text.match(part) ?? []).map(read).flatMap(([name, raw]) => (ofPeople.has(name) && byID.test(raw) ? [raw] : []));

/** A search as a line of it reads: as it was written, those it holds by an ID by name. */
export const saidSearch = (text: string, called: (held: string) => string): string =>
  text.replace(part, (piece) => {
    const [name, raw] = read(piece);
    return ofPeople.has(name) && byID.test(raw) ? `${name}:${/\s/.test(called(raw)) ? `"${called(raw)}"` : called(raw)}` : piece;
  });

/** Whether a search asks for a label. */
export const asksLabels = (text: string): boolean => (text.match(part) ?? []).some((piece) => readAsk(piece) !== null);

/** A search's page; one that asks for nothing lists everything the person can find. */
export const searchAddress = (text: string) => (text ? `/drive/search?q=${encodeURIComponent(text)}` : "/drive/search");

/** The search of what is in a folder or a shared drive, at any depth, its words still to be typed. */
export const searchWithin = (id: string) => searchAddress(`parent:${id}`);
