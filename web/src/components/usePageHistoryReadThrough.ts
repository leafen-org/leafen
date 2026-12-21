import { type Dispatch, type SetStateAction, useEffect, useState } from "react";
import { pageHistoryChangeBlock } from "@/lib/pageHistoryChangeCards";
import { pageHistoryEmptyVersion, type PageHistoryComparedVersion } from "@/lib/pageHistoryChanges";
import type { PageHistoryService } from "@/lib/pageHistoryService";
import type { PageHistoryChange, PageHistorySnapshotResponse } from "@/pageHistoryWire.generated";
import { appendPageHistorySnapshot } from "./pageHistorySnapshotAppend";

/**
 * The entry before the chosen one, as far as its first blocks, which the
 * preview is compared with; `firstVersion`, the oldest of the whole history,
 * is compared with an empty page. Without it the preview shows the version
 * unmarked.
 */
export function usePageHistoryComparedVersion(service: PageHistoryService, previousVersionId: string, firstVersion: boolean) {
  const [compared, setCompared] = useState<PageHistoryComparedVersion | null>(null);
  useEffect(() => {
    if (!previousVersionId) {
      setCompared(firstVersion ? pageHistoryEmptyVersion : null);
      return;
    }
    let current = true;
    service.readComparedSnapshot(previousVersionId).then((result) => {
      if (!current || !result) return;
      setCompared({
        versionId: previousVersionId, blocks: result.blocks, databases: result.databases ?? [], complete: !result.hasMore,
        nextCursor: result.nextCursor, title: result.title, values: result.values,
      });
    }).catch(() => undefined);
    return () => { current = false; };
  }, [firstVersion, previousVersionId, service]);
  return [compared, setCompared] as const;
}

/**
 * A change chosen in a long page's list is of a block its preview may not
 * have read yet, as it reads a page of blocks at a time: the version is read
 * on until it holds the block, or to its end for one the version deleted,
 * and drawn once there. The entry before is then read on too, as far as the
 * block — to its end for one the version added, which is only known as new
 * against all of it — so the change is marked as any other is. Answers
 * whether the preview is still being read to the block: what can't be shown
 * is known only after.
 */
export function usePageHistoryReadThrough({ service, change, preview, setPreview, compared, setCompared, onError }: {
  service: PageHistoryService;
  change: PageHistoryChange | null;
  preview: PageHistorySnapshotResponse | null;
  setPreview: Dispatch<SetStateAction<PageHistorySnapshotResponse | null>>;
  compared: PageHistoryComparedVersion | null;
  setCompared: Dispatch<SetStateAction<PageHistoryComparedVersion | null>>;
  onError: (caught: unknown) => void;
}): boolean {
  const blockId = (change && pageHistoryChangeBlock(change)) ?? "";
  const shown = Boolean(preview?.blocks.some(({ id }) => id === blockId));
  const seeks = Boolean(blockId && preview?.hasMore && preview.nextCursor && !shown);
  const [failed, setFailed] = useState("");
  const seeking = seeks && failed !== blockId;

  useEffect(() => {
    if (!seeking || !preview) return;
    let current = true;
    const readOn = async () => {
      let read = preview;
      while (read.nextCursor && read.hasMore) {
        const next = await service.readPageHistorySnapshot(read.versionId, read.nextCursor);
        if (!current || !next) return;
        read = appendPageHistorySnapshot(read, next);
        if (next.blocks.some(({ id }) => id === blockId)) break;
      }
      setPreview((now) => (now?.versionId === read.versionId && now.blocks.length <= read.blocks.length ? read : now));
    };
    readOn().catch((caught) => {
      if (!current) return;
      setFailed(blockId);
      onError(caught);
    });
    return () => { current = false; };
    // Read on from what the preview held as the change was chosen.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [blockId, preview?.versionId, seeking, service]);

  const before = !blockId || seeking || !compared?.nextCursor || compared.complete || compared.blocks.some(({ id }) => id === blockId)
    ? "" : compared.versionId;
  useEffect(() => {
    if (!before || !compared) return;
    let current = true;
    const readOn = async () => {
      let read = compared;
      while (read.nextCursor && !read.complete) {
        const next = await service.readComparedSnapshot(before, read.nextCursor);
        if (!current || !next) return;
        read = { ...read, blocks: [...read.blocks, ...next.blocks], complete: !next.hasMore, nextCursor: next.nextCursor };
        if (next.blocks.some(({ id }) => id === blockId)) break;
      }
      setCompared((now) => (now?.versionId === before ? read : now));
    };
    // Without the rest of it, the preview shows the block unmarked.
    readOn().catch(() => undefined);
    return () => { current = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [before, blockId, service]);

  return seeking;
}
