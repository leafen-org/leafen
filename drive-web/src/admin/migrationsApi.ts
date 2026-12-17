// The organization's moves from other drives (the admin console's data
// migration): whose files there go to whom here, line by line, each brought
// by an import (files/imports.ts).
import { fetchConsole } from "./consoleOpen";
import { answer, refusalOf } from "../refusals";
import type { Import, ImportSource } from "../files/imports";
import { readAll } from "../api";
import { call } from "./adminApi";

const root = "/drive/import/v1/migrations";

export type MigrationState = "notStarted" | "running" | "partly" | "done";
export type Migration = {
  id: string; name: string; source: ImportSource; state: MigrationState; createdTime: string; createdBy: string;
  lineCount: { all: number; notStarted: number; running: number; stopped: number; done: number };
  files: number; filesDone: number; bytes: number; imported: number; updated: number; unchanged: number; failed: number;
  sharedAtSource: boolean; peopleKnown: number;
};
export type MigrationLine = { line: number; source: string; target: string; targetType: "user" | "sharedDrive"; state: "notStarted" | Import["state"]; import?: Import };
/** A move's own settings, as the original's fourth step: who an address nobody named is here, and which files come. */
export type MigrationSettings = {
  unmapped?: "keep" | "domain"; domain?: string; since?: string; sinceBy?: "created" | "modified"; skip?: string[]; largest?: number;
};
export type MigrationDetail = Migration & { people: Record<string, string>; settings: MigrationSettings; lines: MigrationLine[] };
export type Pair = { source: string; target: string };
export type RefusedLine = Pair & { line: number; reason: string };

/** Lines a move couldn't take, each with why; none of the list was. */
export class LinesRefused extends Error {
  constructor(readonly lines: RefusedLine[]) {
    super(`${lines.length} lines refused`);
  }
}

/** Sends a move's lines; what is refused of them is told line by line. */
async function save(path: string, method: string, body: object): Promise<MigrationDetail> {
  const response = await fetchConsole(path, { method, headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  if (!response.ok) {
    const told = (await response.clone().json().catch(() => null)) as { lines?: RefusedLine[] } | null;
    if (told?.lines) throw new LinesRefused(told.lines);
    throw await refusalOf(response);
  }
  return answer<MigrationDetail>(response);
}

const at = (id: string) => `${root}/${encodeURIComponent(id)}`;

export const migrationsApi = {
  /** Every page of the moves, however many. */
  list: () => readAll((token) =>
    call<{ migrations: Migration[]; nextPageToken?: string }>(token ? `${root}?pageToken=${encodeURIComponent(token)}` : root)
      .then((page) => ({ items: page.migrations, next: page.nextPageToken }))),
  get: (id: string) => call<MigrationDetail>(at(id)),
  make: (name: string, source: ImportSource, lines: Pair[], people: Record<string, string>, settings: MigrationSettings) =>
    save(root, "POST", { name, source, lines, people, settings }),
  addLines: (id: string, lines: Pair[]) => save(at(id), "PATCH", { lines }),
  setPeople: (id: string, people: Record<string, string>) => save(at(id), "PATCH", { people }),
  setSettings: (id: string, settings: MigrationSettings) => save(at(id), "PATCH", { settings }),
  start: (id: string, line: number, files: File[]) =>
    call<Import>(`${at(id)}/lines/${line}/start`, { method: "POST", body: JSON.stringify({ archives: files.map((file) => ({ name: file.name, size: file.size })) }) }),
  share: (id: string, links: boolean, organization: boolean) => call<MigrationDetail>(`${at(id)}/shares`, { method: "POST", body: JSON.stringify({ links, organization }) }),
  remove: (id: string) => call<void>(at(id), { method: "DELETE" }),
  report: async (id: string) => {
    const response = await fetchConsole(`${at(id)}/report`);
    if (!response.ok) throw await refusalOf(response);
    return response.blob();
  },
};

/** The pairs a table holds, pasted or read from a CSV file: two cells a line, apart by a comma, a tab or a semicolon; a heading isn't one. */
export function pairsOf(text: string): Pair[] {
  const cells = (line: string) =>
    [...line.matchAll(/(?:^|[,;\t])(?:"((?:[^"]|"")*)"|([^,;\t]*))/gu)].map((found) => (found[1]?.replaceAll('""', '"') ?? found[2] ?? "").trim());
  return text.replace(/^﻿/u, "").split(/\r?\n/u).filter((line) => line.trim()).map(cells)
    .filter(([source], at) => at > 0 || !/^(?:source|출처)/iu.test(source)).map(([source, target = ""]) => ({ source, target }));
}
