import { useEffect, useRef, useState } from "react";
import { LEAFEN_FILE_TOOL } from "@/lib/bundleSourceWords";
import { nativeArchiveOrigin, sameNativeArchiveOrigin } from "@/lib/nativeArchiveV2";
import { usePageName } from "@/lib/pageNames";
import { api } from "../../api";
import type { Page, Session } from "../../types";
import { moveCarriedOn, sourceCarriedOn } from "./bundleCarriedOn";

/** Where a Leafen file's pages went in the workspace before: what bringing it again changes. */
export type LeafenFileAgain = { pageId: string; title: string };

/**
 * Whether a file chosen was brought into the workspace before, and where, for
 * its card to say before anything is pressed; undefined while that is read,
 * null for a file that wasn't, and for one that can't be read here (its
 * window says why).
 */
export function useLeafenFileAgain(file: File | null, session: Session, workspaceId: string): LeafenFileAgain | null | undefined {
  const [read, setRead] = useState<{ file: File; again: { page: Page | null; roots: string } | null } | null>(null);
  const sessionRef = useRef(session);
  sessionRef.current = session;
  useEffect(() => {
    if (!file) return;
    const controller = new AbortController();
    const { signal } = controller;
    void (async () => {
      const origin = await nativeArchiveOrigin(file);
      const source = sourceCarriedOn((await api.bundleSources(sessionRef.current, workspaceId, LEAFEN_FILE_TOOL, signal)).items, origin, sameNativeArchiveOrigin);
      const move = source && moveCarriedOn((await api.notionMigrations(sessionRef.current, workspaceId, { signal })).items, source.connectionId);
      if (!move) return null;
      const page = move.importTopPageId ? await api.readPage(sessionRef.current, move.importTopPageId, signal).catch(() => null) : null;
      return { page, roots: move.roots.map((root) => root.title).filter(Boolean).join(", ") };
    })().catch(() => null).then((again) => { if (!signal.aborted) setRead({ file, again }); });
    return () => controller.abort();
  }, [file, workspaceId]);
  const again = read?.file === file ? read?.again : undefined;
  const title = usePageName(again?.page);
  if (!file) return null;
  return again && { pageId: again.page?.id ?? "", title: again.page ? title : again.roots };
}
