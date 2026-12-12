import type { WorkspaceActivityRecord } from "@/workspaceActivityWire.generated";

/**
 * The sentence a permission line reads with (inbox.sentences): access the
 * pages above gave restored, or taken away — a share going to no access
 * (page_share_unlink_notices.go) — or else permissions changed. Each names its person, and the
 * reader's own has its own words (permissionLineContext).
 */
export function permissionLineSentence(record: WorkspaceActivityRecord): "permission" | "permissionRestricted" | "permissionRestored" {
  if (record.kind === "restored") return "permissionRestored";
  const changes = record.permissions?.length ? record.permissions : [record];
  return changes.some((change) => change.toRole === "none") ? "permissionRestricted" : "permission";
}

/**
 * The context of a permission line's sentence: the reader's own change has
 * its own words where a language words it apart (Korean's "내가 …의 권한을
 * 바꿈" beside "〈name〉님이 …"); a language without them names the reader in
 * the person's sentence.
 */
export function permissionLineContext(actorId: string | undefined, readerId: string | undefined): "self" | undefined {
  return actorId && actorId === readerId ? "self" : undefined;
}
