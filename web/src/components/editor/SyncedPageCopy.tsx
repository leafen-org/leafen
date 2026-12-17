import { useContext, useEffect, useState } from "react";
import type { GraphBlock } from "@/contentGraph";
import { blockItemText } from "./blockItemLabels";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { SyncedOriginalTrail, syncedPageShownAround } from "./syncedBlockContext";
import type { SyncedBlockSource } from "./syncedBlockModel";
import { SyncedOriginalEditor } from "./SyncedOriginalEditor";
import { SyncedOriginalGone } from "./SyncedOriginalGone";
import { syncedOriginalPlace } from "./syncedOriginalPlace";
import styles from "./editorStyles.generated.module.css";

/**
 * A synced copy showing a whole page's body draws the page's top level where
 * it stands and edits it there, with that page's editor and under its
 * permission. Copies showing pages that show copies go in no further than a
 * page's body shown twice on the way in, the open page's own counted (a copy
 * of a page on that page shows its other blocks once; pages A and B each
 * holding a copy of the other show, opened at A, A's lines, B's, A's again
 * and B's again): the copy that
 * would show a page a third time shows nothing, not even a notice. While the
 * page is in the trash it says so with a way to open the page, its content
 * coming back once the page is restored.
 */
export function SyncedPageCopy({ adapter, block, source }: {
  adapter: NativeEditorGraphAdapter;
  block: GraphBlock;
  source: SyncedBlockSource;
}) {
  const trail = useContext(SyncedOriginalTrail);
  const session = adapter.session;
  // Whether the page is in the trash: null until read.
  const [trashed, setTrashed] = useState<boolean | null>(null);
  const inside = syncedPageShownAround(trail, adapter.pageId, source.pageId) >= 2;
  useEffect(() => {
    if (!session || inside) return;
    let cancelled = false;
    syncedOriginalPlace(session, adapter.pageId, block.id, `page ${source.pageId}`)
      .then((original) => { if (!cancelled) setTrashed(original.inTrash === true); })
      .catch(() => { if (!cancelled) setTrashed(false); });
    return () => { cancelled = true; };
  }, [adapter.pageId, block.id, inside, session, source.pageId]);
  if (!session) return <div className={styles.syncedMissing}>{blockItemText("synced.unavailable")}</div>;
  if (inside || trashed === null) return null;
  if (trashed) return <SyncedOriginalGone pageId={source.pageId} pageCopy />;
  return <SyncedOriginalEditor session={session} pageId={source.pageId} blockId={source.blockId} wholePage
    workspaceId={adapter.workspaceId} readOnly={adapter.readOnly} copy={{ blockId: block.id, page: () => adapter }} />;
}
