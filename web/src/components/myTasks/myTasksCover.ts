import type { MutableRefObject } from "react";
import type { GraphView } from "@/contentGraph";
import type { PagePresentationChange } from "@/components/page/pagePresentation";

/**
 * Writes a change of "내 작업"'s cover into its first view's settings, where
 * its star is kept, the page showing it at once; given back as it was where
 * the server keeps none of it (a file not the workspace's), false then.
 */
export async function changeMyTasksCover(latest: MutableRefObject<readonly GraphView[]>, save: (views: readonly GraphView[]) => Promise<void>,
  show: (views: readonly GraphView[]) => void, change: PagePresentationChange): Promise<boolean> {
  const was = latest.current;
  const next = was.map((view, index) => index ? view : { ...view, config: { ...view.config,
    ...(change.cover !== undefined ? { myTasksCover: change.cover || undefined } : {}),
    ...(change.coverPosition !== undefined ? { myTasksCoverPosition: change.coverPosition } : {}) } });
  try {
    await save(next);
    return true;
  } catch {
    latest.current = was;
    show(was);
    return false;
  }
}
