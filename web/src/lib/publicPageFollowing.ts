import type { PublicContentSnapshotResult } from "@/publicContentWire.generated";
import type { PublicContentPageChange, PublicContentWindowRequest } from "./publicContentDocument";
import type { PublicContentFollowing } from "./publicContentFollow";

// A page too long to be told whole is read again no sooner than this after
// it last was.
const READ_AGAIN_REST_MS = 10_000;
// A source the server said shows the page no more, and then said still does,
// is followed again after this.
const FOLLOW_AGAIN_MS = 5_000;

/** Reads the whole of a page again, window by window, as one change of all of it. */
export async function readPublicPageAgain(
  snapshot: (input: PublicContentWindowRequest, options: { signal: AbortSignal }) => Promise<PublicContentSnapshotResult>,
  pageId: string,
  signal: AbortSignal,
): Promise<PublicContentPageChange> {
  const first = await snapshot({ pageId }, { signal });
  const graph = [...first.graph];
  const marks = [first.mark ?? ""];
  let last = first;
  while (last.graphHasMore && last.graphNextCursor) {
    const cursor = last.graphNextCursor;
    last = await snapshot({ pageId, sourceRevision: first.sourceRevision, graphCursor: cursor }, { signal });
    if (last.graphHasMore && last.graphNextCursor === cursor) throw new Error("public content graph cursor repeated");
    graph.push(...last.graph);
    marks.push(last.mark ?? "");
  }
  return { pageId, whole: true, marks, read: { ...first, graph, graphNextCursor: null, graphHasMore: false } };
}

/**
 * Follows one page a visitor's tab shows, from the marks of what was read of
 * it: each change goes to `change`; a page behind by more than the server
 * tells is read again with `read`; and once the source shows it no more
 * `ended` asks what an opening of it would answer, and whether it is shown
 * after all. Returns what ends it.
 */
export function followPublicPage({ following, pageId, marks, change, read, ended }: {
  following: Pick<PublicContentFollowing, "follow">;
  pageId: string;
  marks: readonly string[];
  change: (change: PublicContentPageChange) => void;
  read: (signal: AbortSignal) => Promise<PublicContentPageChange>;
  ended: () => Promise<boolean>;
}): () => void {
  const over = new AbortController();
  let held = marks;
  let stop: (() => void) | null = null;
  let timer = 0;
  let readAt = Number.NEGATIVE_INFINITY;
  let reading = false;
  const take = (next: PublicContentPageChange) => {
    held = next.marks ?? (next.mark ? [next.mark] : held);
    change(next);
  };
  const follow = () => {
    stop?.();
    stop = following.follow(pageId, () => held, (heard) => {
      if (over.signal.aborted) return;
      if (heard.ended) {
        stop?.();
        stop = null;
        void ended().then((shown) => {
          if (shown && !over.signal.aborted) timer = window.setTimeout(follow, FOLLOW_AGAIN_MS);
        });
      } else if (heard.again) {
        readAgain();
      } else if (heard.read) {
        take(heard);
      }
    });
  };
  const readAgain = () => {
    if (reading) return;
    reading = true;
    timer = window.setTimeout(() => {
      readAt = performance.now();
      read(over.signal).then((whole) => {
        reading = false;
        if (over.signal.aborted) return;
        take(whole);
        if (stop) follow();
      }, () => {
        // What shows stays; the next word, or the socket opened anew, has it read again.
        reading = false;
      });
    }, Math.max(0, readAt + READ_AGAIN_REST_MS - performance.now()));
  };
  follow();
  return () => {
    over.abort();
    window.clearTimeout(timer);
    stop?.();
    stop = null;
  };
}
