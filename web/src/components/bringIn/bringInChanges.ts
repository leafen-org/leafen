import type { About, Contents, Part } from "@/bringInWire.generated";
import { tellsApart } from "../../../../shared-web/src/takeLinkTells";

// What changed in what a link gives between the window that showed it and
// now: only what the two say of themselves is held against each other, and
// only what differs is told.

/** One thing that differs: a count of what is in it, or a part or a role that is new or gone, by its name. */
export type BringInChange =
  | { what: "count"; of: string; before: number; after: number }
  | { what: "partNew" | "partGone" | "roleNew"; name: string };

const OFF = ["automation", "sends", "frame"] as const;

/** Every count of an About, by what it counts: what it holds, what comes in off, what could run on a computer. */
function countsOf(about: About): Map<string, number> {
  const counts = new Map<string, number>();
  const add = (of: string, n: number) => counts.set(of, (counts.get(of) ?? 0) + n);
  const holds = (contents: Contents) => {
    for (const { of, n } of contents.counts ?? []) if (!tellsApart.has(of)) add(`counts.${of}`, n);
    for (const what of OFF) add(`what.${what}`, contents.shut?.[what] ?? 0);
    add("what.risky", contents.risky?.length ?? 0);
  };
  for (const part of about.parts) holds(part.holds);
  return counts;
}

/** A part and its kind: the same one told by both, whatever stands beside it now. */
export const samePart = (one: { n: number; kind: string }, other: { n: number; kind: string }) => one.n === other.n && one.kind === other.kind;

export function bringInChanges(before: About, about: About): BringInChange[] {
  const was = countsOf(before), now = countsOf(about);
  const gone = (from: readonly Part[], other: readonly Part[]) => from.filter((part) => !other.some((each) => samePart(part, each)));
  const roles = new Set((before.roles ?? []).map((role) => role.id));
  return [
    ...gone(about.parts, before.parts).map((part) => ({ what: "partNew" as const, name: part.title })),
    ...gone(before.parts, about.parts).map((part) => ({ what: "partGone" as const, name: part.title })),
    ...[...new Set([...was.keys(), ...now.keys()])].flatMap((of) => {
      const [first, then] = [was.get(of) ?? 0, now.get(of) ?? 0];
      return first === then ? [] : [{ what: "count" as const, of, before: first, after: then }];
    }),
    ...(about.roles ?? []).filter((role) => !roles.has(role.id)).map((role) => ({ what: "roleNew" as const, name: role.name })),
  ];
}
