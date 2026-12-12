import { useEffect, useState } from "react";
import { api } from "@/api";
import { loadSession } from "@/lib/authSessionStore";

// What a page's policy read said, by workspace and page, so a menu opened
// again shows it at once; read again when older than this.
const known = new Map<string, { off: boolean; at: number }>();
const FRESH_MS = 30_000;

/**
 * Whether the page's export is kept in for the person — by the organization's
 * DLP policy, its sharing security or the page's teamspace — as the server
 * decides it (workspaceExportPolicyRefusal), read through the policy it
 * answers the export dialog with. A page's menus dim "내보내기" with the
 * reason beside it, and "페이지 내용 복사하기" with it, which copies the whole
 * page as an export would and goes with the export, as the two rows go
 * together for a guest without full access (copiesPageContents): 2026-12-02,
 * an organization's DLP blocked exports and the copy still went, the export
 * row saying nothing until pressed. False while unread or unknown.
 */
export function usePageExportsOff(page: { id: string; workspaceId: string } | null | undefined, active = true): boolean {
  const pageId = page?.id ?? "", workspaceId = page?.workspaceId ?? "";
  const key = pageId && workspaceId ? `${workspaceId}:${pageId}` : "";
  const [read, setRead] = useState<{ key: string; off: boolean } | null>(null);
  useEffect(() => {
    if (!key || !active) return undefined;
    const kept = known.get(key);
    if (kept && Date.now() - kept.at < FRESH_MS) return undefined;
    const session = loadSession();
    if (!session) return undefined;
    let current = true;
    api.workspaceExportPolicy(session, workspaceId, "page", pageId).then((policy) => {
      known.set(key, { off: !policy.allowed, at: Date.now() });
      if (current) setRead({ key, off: !policy.allowed });
    }, () => undefined);
    return () => { current = false; };
  }, [active, key, pageId, workspaceId]);
  return read?.key === key ? read.off : known.get(key)?.off === true;
}
