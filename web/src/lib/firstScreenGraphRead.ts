import type { CachedContentGraph } from "./localFirstProductCache";
import type { LocalFirstSnapshot, LocalFirstSnapshotIdentity } from "./localFirstSnapshotLifecycle";

type GraphCopy = LocalFirstSnapshot<CachedContentGraph> | null;

/**
 * The copy of the page opened at the app's start that the first screen drew
 * the workspace with (prepareCachedProductRoute) is the page's own first read
 * of its copy too: the page read it from the device's store again right
 * after. The first screen's copy is kept here and the page's first read of
 * its copy takes it; that read takes or lets go of it whatever page it is
 * for, and one nobody took goes a few seconds after, so it never stands in
 * for a later read.
 * A long page's copy, which the first screen doesn't draw, isn't kept: the
 * page reads it once the workspace is drawn, and handed over at once its long
 * body was drawn over the workspace's first screen instead (a page of 30,000
 * lines showed its first lines some 1.5 s later).
 */
const KEPT_MS = 5_000;
let kept: { identity: LocalFirstSnapshotIdentity; copy: GraphCopy } | null = null;

const same = (a: LocalFirstSnapshotIdentity, b: LocalFirstSnapshotIdentity) =>
  a.key === b.key && a.principalId === b.principalId && a.serverKey === b.serverKey;

/** Keeps the copy the first screen drew for the page's own first read. */
export function keepFirstScreenGraph(identity: LocalFirstSnapshotIdentity, copy: GraphCopy) {
  const entry = { identity: { key: identity.key, principalId: identity.principalId, serverKey: identity.serverKey }, copy };
  kept = entry;
  window.setTimeout(() => { if (kept === entry) kept = null; }, KEPT_MS);
}

/** The page's own read of its copy: the first screen's, when it drew this page's, else `read()`. */
export function graphReadAfterFirstScreen(identity: LocalFirstSnapshotIdentity, read: () => Promise<GraphCopy>): Promise<GraphCopy> {
  const first = kept;
  kept = null;
  return first && same(first.identity, identity) ? Promise.resolve(first.copy) : read();
}
