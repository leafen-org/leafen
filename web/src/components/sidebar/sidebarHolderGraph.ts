import { useEffect, useState } from "react";
import type { ContentGraph } from "@/contentGraph";
import { withKeptWrites, type KeptGraphWrites } from "@/components/product/snapshotKeptWrites";
import { useProductPages } from "@/components/product/productPagesContext";
import { collectAuthenticatedContentGraph, collectContentGraphStructure } from "@/lib/authenticatedContentGraph";
import { contentGraphOutboxOf } from "@/lib/contentGraphSend";
import { isServerUnreachable, readUntilServerAnswers } from "@/lib/serverReach";
import { afterOwnWrites } from "@/lib/ownWritesInFlight";
import { drawGraphBeside, onGraphChanged } from "@/lib/sidebarGraphFollow";
import type { Session } from "@/types";

export type HolderGraph = { status: "loading" } | { status: "missing" } | { status: "ready"; graph: ContentGraph; canEdit: boolean };

/**
 * The content of the page holding a database, every window of it in one
 * snapshot as the page itself is read — a section's rows and "모두 보기"
 * are the view's, all of them — again when the revision changes, and not at
 * all until enabled; and again when it changed elsewhere — another screen
 * or device, the API, an agent — as the change socket hears it
 * (lib/sidebarGraphFollow.ts), after this tab's own changes on their way
 * have landed, once for the words heard while a read was under way. The
 * changes to it that wait here for the server show with it: with the server
 * out of reach, a reread keeps what was read and shows them on it, and it is
 * read again once they are sent, or once the server may answer
 * (readUntilServerAnswers) — read first while it didn't, a section stayed
 * without its database's name and rows after the server was back.
 * With `rows` false its databases' rows are left out, for a reader that needs
 * none of them (a list of views, a name, an icon, a menu): a page of many
 * rows is read a window of a hundred at a time.
 */
export function useHolderGraph(session: Session, pageId: string, enabled = true, revision: number | string = 0, rows = true): HolderGraph {
  // What was read is kept apart from what shows, which holds the changes
  // waiting here: a reread the server can't answer shows them on what was
  // read, not again on what showed (made again, a move goes by where the
  // blocks stand after it).
  const [state, setState] = useState<{ key: string; graph: HolderGraph; read?: ContentGraph }>({ key: "", graph: { status: "loading" } });
  const [sent, setSent] = useState(0);
  // The words heard that its graph changed elsewhere, and the last one read for.
  const [word, setWord] = useState(0);
  const [heard, setHeard] = useState(0);
  const key = `${pageId}:${revision}:${sent}:${heard}`;
  const outbox = useProductPages()?.mutationOutbox ?? contentGraphOutboxOf(session);
  useEffect(() => {
    if (!enabled) return undefined;
    const stopDrawn = drawGraphBeside(pageId);
    const stopHeard = onGraphChanged(pageId, () => setWord((value) => value + 1));
    return () => { stopDrawn(); stopHeard(); };
  }, [enabled, pageId]);
  // A read under way isn't called off for a word: the words heard meanwhile are read for once it is back.
  const settled = state.key === key;
  useEffect(() => {
    if (!settled || heard === word) return undefined;
    let live = true;
    void afterOwnWrites().then(() => { if (live) setHeard(word); });
    return () => { live = false; };
  }, [heard, settled, word]);
  useEffect(() => {
    if (!outbox) return undefined;
    let kept = false;
    let live = true;
    // A change kept for the server meanwhile — a row made offline in the page's table here, or in another tab of this
    // device — shows at once on what was read, as the page's table shows it (2026-12-09: the section showed it only
    // once sent): one of this tab as its lane tells the page's change kept, another tab's as the outbox tells of a
    // change from elsewhere, read a moment after the last of a burst. Not at every change the outbox tells of: each
    // read reads every change kept, and a page typed in with changes waiting read them all again at each of its own.
    // A change of this tab answered at once shows as the page is read again.
    let settling: ReturnType<typeof setTimeout> | undefined;
    const showKept = () => {
      clearTimeout(settling);
      settling = setTimeout(() => void outbox.pendingGraphWrites(pageId).then((writes) => {
        if (live) setState((shown) => shown.graph.status === "ready" && shown.read && shown.key.startsWith(`${pageId}:`)
          ? { ...shown, graph: { ...shown.graph, graph: withKeptWrites({ graph: shown.read }, writes as KeptGraphWrites).graph } } : shown);
      }, () => undefined), 250);
    };
    const stopChanges = outbox.subscribeChangesElsewhere(showKept);
    const stopLane = outbox.subscribeGraphLane((event) => {
      if (event.kind === "kept" && event.pageId === pageId) {
        kept = true;
        showKept();
      }
      if (event.kind !== "drained" || !kept) return;
      // One made since the lane read what it sent waits on, told as it goes.
      kept = outbox.graphPagesWaiting.has(pageId);
      setSent((value) => value + 1);
    });
    return () => { live = false; clearTimeout(settling); stopChanges(); stopLane(); };
  }, [outbox, pageId]);
  useEffect(() => {
    if (!enabled) return undefined;
    let current = true;
    // Change by change, each placing its blocks as the server will, and a row's values kept as written (snapshotKeptWrites.ts).
    const waiting = () => outbox?.pendingGraphWrites(pageId).then((writes) => writes as KeptGraphWrites, (): KeptGraphWrites => []) ?? [];
    const stop = readUntilServerAnswers(async () => {
      try {
        const read = await (rows ? collectAuthenticatedContentGraph(session, pageId, null, () => current) : collectContentGraphStructure(session, pageId, () => current));
        if (!current || !read) return;
        const kept = await waiting();
        if (current) setState({ key, read: read.graph, graph: { status: "ready", graph: withKeptWrites({ graph: read.graph }, kept).graph, canEdit: read.canEdit === true } });
      } catch (error) {
        if (!current) return;
        const kept = isServerUnreachable(error) ? await waiting() : [];
        if (current) setState((shown) => shown.graph.status === "ready" && shown.read && isServerUnreachable(error) && shown.key.startsWith(`${pageId}:`)
          ? { key, read: shown.read, graph: { ...shown.graph, graph: withKeptWrites({ graph: shown.read }, kept).graph } }
          : { key, graph: { status: "missing" } });
        // Unanswered, it is read again once the server may answer.
        if (isServerUnreachable(error)) throw error;
      }
    }, () => undefined);
    return () => {
      current = false;
      stop();
    };
  }, [enabled, key, outbox, pageId, rows, session]);
  // A reread keeps showing what was read until it comes back.
  return state.key === key || state.key.startsWith(`${pageId}:`) ? state.graph : { status: "loading" };
}
