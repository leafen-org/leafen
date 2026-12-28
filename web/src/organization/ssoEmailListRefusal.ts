import i18next from "i18next";

import { enterpriseSAMLErrorCodes } from "@/enterpriseSAMLWire.generated";
import { errorField } from "@/lib/errorField";
import { LocalizedError } from "@/lib/settingsErrors";
import { placedValues } from "../../../shared-web/src/typedValues";
import { listed } from "@/lib/sentenceGap";

/** The emails a refusal names in its words; the rest are counted. */
const EMAILS_NAMED = 3;
/** The line numbers a refusal's lines name; the rest are counted. */
const LINES_NAMED = 20;

/**
 * A list named by email refused for the lines that can't be on it: its
 * words name the emails and the rule they go by, and places says where each
 * stands in the list sent, so the text the list was read from can point at
 * those lines.
 */
export class EmailListRefused extends LocalizedError {
  readonly places: number[];

  constructor(message: string, places: number[], options?: ErrorOptions) {
    super(message, options);
    this.places = places;
  }
}

/** What a list named by email is: a connection's group's people, the server's own group's, or a connection's administrators. */
export type EmailList = "group" | "serverGroup" | "administrators";

const refusedWords = {
  group: "workspaceSettingsDialog:serverSSO.groupMembersRefused",
  serverGroup: "workspaceSettingsDialog:serverSSO.ownGroupMembersRefused",
  administrators: "workspaceSettingsDialog:serverSSO.administratorsRefused",
} as const;

/**
 * A change to a list named by email — a company group's people, a
 * connection's administrators — refused for the lines it puts on that can't
 * be on it, said with those lines and the rule each line goes by: the server
 * names each line by its place in the add list sent, and the emails sent say
 * which they are — one named by their account's ID, the name they were
 * picked by. Any other failure is handed on as it came.
 */
export function emailListRefusal(error: unknown, { add: emails, known = [] }: EmailListChange, list: EmailList): unknown {
  const code = list === "administrators" ? enterpriseSAMLErrorCodes.administratorInvalid : enterpriseSAMLErrorCodes.companyGroupMembersInvalid;
  if (errorField(error, "code") !== code) return error;
  const fields = errorField(error, "fields");
  const places = Array.isArray(fields) ? fields.flatMap((name: unknown) => {
    const place = typeof name === "string" ? /^add\[(\d+)\]$/u.exec(name) : null;
    const index = place ? Number(place[1]) : -1;
    return emails[index]?.trim() ? [index] : [];
  }) : [];
  if (!places.length) return error;
  const lines = places.map((index) => known.find((person) => !person.email && person.userId === emails[index])?.name || emails[index].trim());
  const named = listed(lines.slice(0, EMAILS_NAMED));
  const more = lines.length - EMAILS_NAMED;
  const said = more > 0 ? i18next.t("workspaceSettingsDialog:serverSSO.refusedEmailsMore", { emails: named, count: more }) : named;
  return new EmailListRefused(i18next.t(refusedWords[list], { emails: said }), places, { cause: error });
}

/**
 * The emails a list's text names, one a line or parted by commas and
 * semicolons, each once and in the order first written — the list as it is
 * sent — with where each first stands in the text.
 */
export function emailListEntries(text: string): { emails: string[]; spans: Array<[number, number]> } {
  const emails: string[] = [];
  const spans: Array<[number, number]> = [];
  const seen = new Set<string>();
  for (const { 1: email, index } of text.matchAll(placedValues("spaces", "semicolons"))) {
    if (seen.has(email)) continue;
    seen.add(email);
    emails.push(email);
    spans.push([index, index + email.length]);
  }
  return { emails, spans };
}

/** One on such a list, as the server names them; one with no email ("") goes by their account's ID. */
export type ListedPerson = { userId: string; name: string; email: string; /** A guest of the server. */ guest?: boolean };

/**
 * Who a save of a list named by email puts on it and takes off it, one with
 * no email by their account's ID; the rest stays as the list holds them then.
 * known is whom the dialog showed by name, for what is said of the save.
 */
export type EmailListChange = { add: string[]; remove: string[]; known?: ListedPerson[] };

/**
 * What a list's text changes against the list as it was read, compared
 * without case as the server's emails are: the emails new in the text, each
 * with where it stands in the text, and the ones read that the text no
 * longer names. Sent alone, they leave whoever another administrator put on
 * or took off meanwhile as that left them.
 */
export function emailListChange(read: string[], text: string): { add: string[]; remove: string[]; spans: Array<[number, number]> } {
  const { emails, spans } = emailListEntries(text);
  const seen = new Set(read.map((email) => email.trim().toLowerCase()));
  const named = new Set<string>();
  const add: string[] = [];
  const addSpans: Array<[number, number]> = [];
  emails.forEach((email, index) => {
    const key = email.toLowerCase();
    named.add(key);
    if (seen.has(key)) return;
    seen.add(key);
    add.push(email);
    addSpans.push(spans[index]);
  });
  return { add, remove: read.filter((email) => !named.has(email.trim().toLowerCase())), spans: addSpans };
}

/** The text's line numbers (from 1) of the places refused, said in order: the first ones named, the rest counted. */
export function refusedLinesText(text: string, spans: Array<[number, number]>, places: number[]): string {
  const starts = places.flatMap((place) => spans[place] ? [spans[place][0]] : []).sort((left, right) => left - right);
  const lines: number[] = [];
  let line = 1;
  let read = 0;
  for (const start of starts) {
    for (; read < start; read += 1) if (text[read] === "\n") line += 1;
    if (lines.at(-1) !== line) lines.push(line);
  }
  const named = listed(lines.slice(0, LINES_NAMED));
  const more = lines.length - LINES_NAMED;
  return i18next.t("workspaceSettingsDialog:serverSSO.refusedLines", {
    lines: more > 0 ? i18next.t("workspaceSettingsDialog:serverSSO.refusedLinesMore", { lines: named, count: more }) : named,
  });
}
