// What the audit log says of the reads the server recorded: what someone
// opened apart from what came up beside others in a list, a search or a
// preview, and one line for the same person's reads of the same thing within
// a short while. Every read stays in the log and its export; only the lines
// drawn are fewer.

/** The kind of event a read is, as the log's filter names it (the server's organization_audit_kinds.go). */
export const READ_OPENED = "content.read:open", READ_LISTED = "content.read:list";

const READ = "content.read";
const TOGETHER_MS = 10 * 60_000;

type AuditRead = { action: string; actorId?: string; targetType?: string; targetId?: string; metadata?: Record<string, unknown> };

/** Whether a line is of something that came up beside others and wasn't opened. */
export function auditReadListed(event: { action: string; metadata?: Record<string, unknown> }) {
  return event.action === READ && event.metadata?.how === "list";
}

/** The kind an event is, as the filter offers it. */
export function auditEventKind(event: { action: string; metadata?: Record<string, unknown> }) {
  return event.action !== READ ? event.action : auditReadListed(event) ? READ_LISTED : READ_OPENED;
}

/**
 * The lines with one person's reads of one thing within ten minutes as one,
 * through the same way in and connection, which their line names: opened where
 * any of them opened it, else listed; the newest of those stands for them.
 */
export function withoutRepeatedReads<T extends AuditRead>(events: readonly T[], at: (event: T) => number): T[] {
  const shown = new Map<string, number[]>(), repeated = new Set<T>();
  // A share link's visitors are no one the log can tell apart: their lines stay as they are.
  const reads = events.filter((event) => event.action === READ && event.actorId && event.metadata?.via !== "share");
  for (const listed of [false, true]) {
    for (const event of reads) {
      if (auditReadListed(event) !== listed) continue;
      const key = JSON.stringify([event.actorId, event.targetType, event.targetId, event.metadata?.via, event.metadata?.client]);
      const times = shown.get(key) ?? [], time = at(event);
      if (times.some((other) => Math.abs(other - time) <= TOGETHER_MS)) repeated.add(event);
      else shown.set(key, [...times, time]);
    }
  }
  return repeated.size ? events.filter((event) => !repeated.has(event)) : [...events];
}

/** The kinds an `action` filter names, and whether they are the ones left out. */
export function auditKindsAsked(action: string) {
  const names = action ? action.split(",") : [];
  return { left: names.some((name) => name.startsWith("-")), kinds: names.map((name) => name.replace(/^-/u, "")) };
}

/** The filter that reads only `kinds`, or everything but them. */
export function auditKindsFilter(kinds: readonly string[], left: boolean) {
  return kinds.map((kind) => (left ? `-${kind}` : kind)).join(",");
}
