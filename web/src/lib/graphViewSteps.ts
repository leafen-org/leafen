import { blockInPlace, compareGraphOrder, graphViewUpdates, type ContentGraph, type GraphOperation, type GraphProperty, type GraphView } from "@/contentGraph";
import { dashboardLayoutOf, withDashboardLayout } from "@/lib/dashboardLayout";
import { dashboardLayoutWithChange } from "@/lib/dashboardLayoutStep";
import { leftLinkedView } from "@/lib/databaseStarterLinked";
import { graphOperationRuns } from "@/lib/nativeGraphAuthority";
import { viewSettingWithChange } from "@/lib/viewSettingChange";

/**
 * A person's change to a database's views as one step of the page's ⌘Z:
 * each view as it was (none for a view it makes) and as the change left it,
 * and the properties made with them (a new board's "상태"), which go and
 * come back with the step (a board added goes with its "상태" at one ⌘Z; a
 * column hidden comes back at the next). A view deleted has no `after`: it
 * comes back to its place among the tabs, the view shown meanwhile staying,
 * a dashboard with its widgets, and the blocks it was the view of (`blocks`)
 * name it again.
 */
export type GraphViewStep = {
  views: GraphViewChange[];
  madeProperties: string[];
  blocks?: { id: string; before: unknown; after: unknown }[];
};
type GraphViewChange = { before?: GraphView; after: GraphView } | { before: GraphView; after?: undefined };
const changeId = ({ before, after }: GraphViewChange) => (after ?? before!).id;

// The step that made each view, by its key in the page's history.
const madeBy = new Map<string, string>();

/** The key a change to views is kept by in the page's history, `sent` telling one from the next. */
export function graphViewStepKey(step: GraphViewStep, sent: number) {
  const key = `view-step/${step.views.map(({ before, after }) => (after ?? before)?.id).join(",")}/${sent}`;
  for (const { before, after } of step.views) if (!before && after) madeBy.set(after.id, key);
  return key;
}

/** The key of the step that made a view, once: what the view was made for went elsewhere, and its step with it (databasePlacedBeside.ts). */
export function takeViewMadeStep(viewId: string) {
  const key = madeBy.get(viewId);
  madeBy.delete(viewId);
  return key;
}

/**
 * The step a write to views makes on the graph as drawn, or none when it
 * changes nothing. A linked view waiting in its "새 보기" counts as the view
 * it stays when left (leftLinkedView): left, or made the layout it waited
 * as, it is no step, ⌘Z taking
 * the source's link away (sourceLinkStep.ts); a view of the source chosen
 * there is a step of its own, ⌘Z bringing back the table it waited as.
 */
export function graphViewStepOf(graph: ContentGraph, operations: readonly GraphOperation[]): GraphViewStep | null {
  const views = operations.flatMap((operation): GraphViewChange[] => {
    // The server takes a dashboard's widgets away with it.
    if (operation.kind === "deleteView") return graph.views.filter((view) => view.id === operation.viewDeletion.id
      || view.config.dashboardViewId === operation.viewDeletion.id).map((before) => ({ before }));
    // One written from the view it was made from (a dashboard's layout) changes that one, ahead of the drawing.
    if (operation.kind === "updateView") return [{ before: operation.viewUpdate.base, after: operation.viewUpdate.view }];
    if (operation.kind !== "upsertView") return [];
    const before = graph.views.find((view) => view.id === operation.view.id);
    return [{ before: before?.config.linkedStarterPending === true ? leftLinkedView(before) : before, after: operation.view }];
  });
  const madeProperties = operations.flatMap((operation) => operation.kind === "upsertProperty"
    && !graph.properties.some((property) => property.id === operation.property.id) ? [operation.property.id] : []);
  const changed = views.some(({ before, after }) => !before || JSON.stringify(before) !== JSON.stringify(after));
  if (!changed) return null;
  const blocks = views.every(({ after }) => after) ? [] : operations.flatMap((operation) => {
    const before = operation.kind === "upsertBlock" ? graph.blocks.find(({ id }) => id === operation.block.id)?.content.viewId : undefined;
    return operation.kind === "upsertBlock" && before !== operation.block.content.viewId
      ? [{ id: operation.block.id, before, after: operation.block.content.viewId }] : [];
  });
  return { views, madeProperties, ...(blocks.length ? { blocks } : {}) };
}

/** A step held in the page's history, which what is typed on in the same setting joins (typedOnViewStep). */
export type HeldViewStep = { step: GraphViewStep };

/**
 * The step `held` with what `next` typed on in the same setting of the same
 * view — a filter's value, letter by letter — as one, or null for any other
 * change. It gives back what takes `next`'s part out again.
 */
export function typedOnViewStep(held: HeldViewStep, next: GraphViewStep): (() => void) | null {
  const [was, now] = [held.step, next], [first, last] = [was.views[0], now.views[0]];
  const plain = [was, now].every(({ views, madeProperties, blocks }) => views.length === 1 && !madeProperties.length && !blocks);
  if (!plain || !first.before || !first.after || !last.before || !last.after || first.after.id !== last.after.id) return null;
  const settings = ({ before, after }: { before: GraphView; after: GraphView }) => changedKeys(before.config, after.config).join();
  if (settings({ before: first.before, after: first.after }) !== settings({ before: last.before, after: last.after })) return null;
  const joined = held.step = { ...was, views: [{ before: first.before, after: last.after }] };
  return () => { if (held.step === joined) held.step = was; };
}

const changedKeys = (from: Record<string, unknown>, to: Record<string, unknown>) => [...new Set([...Object.keys(from), ...Object.keys(to)])]
  .filter((key) => JSON.stringify(from[key]) !== JSON.stringify(to[key])).sort();

/**
 * The pages a step's writes went to (graphOperationRuns), which taking it
 * back or making it again writes: its views' page, and each property it made
 * by the page that holds it — a linked database's on its source's page.
 */
export function graphViewStepPages(
  graph: ContentGraph,
  pageId: string,
  operations: readonly GraphOperation[],
  step: GraphViewStep,
) {
  const runs = graphOperationRuns(graph, pageId, operations) ?? [];
  const pageOf = (holds: (operation: GraphOperation) => boolean) => runs.find((run) => run.operations.some(holds))?.pageId ?? pageId;
  const made = new Map<string, string[]>();
  for (const id of step.madeProperties) {
    const holder = pageOf((operation) => operation.kind === "upsertProperty" && operation.property.id === id);
    made.set(holder, [...made.get(holder) ?? [], id]);
  }
  return { views: pageOf(({ kind }) => kind === "upsertView" || kind === "updateView" || kind === "deleteView"), madeProperties: [...made] };
}

/**
 * Taking the step back (forward false) or making it again, on the pages its
 * writes went to (graphViewStepPages). Both ways it is drawn at the press
 * (graphAfterViewStep); taken back, its views are written, then the properties
 * it made deleted; made again, those properties come back on the server
 * before the views naming them are written, and the screen goes back when
 * the server refuses them. Read again after, for their values and a name the
 * server told apart.
 */
export function graphViewStepCommand(
  held: HeldViewStep,
  operations: readonly GraphOperation[],
  pages: ReturnType<typeof graphViewStepPages>,
  page: {
    graph: () => ContentGraph;
    setGraph: (next: (current: ContentGraph) => ContentGraph) => void;
    /** Whether the server took the change itself, where the step waits for that: refused, there is nothing to take back. */
    sent?: () => Promise<boolean>;
    restoreProperty: (holder: string, id: string) => Promise<unknown>;
    commitViews: (writes: GraphOperation[]) => Promise<boolean>;
    unmakeProperties: (ids: string[], holder: string) => Promise<boolean>;
    reread: () => Promise<void>;
  },
) {
  const made = pages.madeProperties.flatMap(([, ids]) => ids);
  // The properties it made as last taken away, which come back so.
  let madeBack = operations.flatMap((operation) => operation.kind === "upsertProperty" && made.includes(operation.property.id) ? [operation.property] : []);
  return async (forward: boolean) => {
    const graph = page.graph();
    held.step = graphViewStepAsShown(held.step, graph);
    const taken = graphViewStepStanding(held.step, graph, forward);
    const shown = graph.properties.filter(({ id }) => made.includes(id));
    if (!forward && shown.length) madeBack = shown;
    const writes = [...graphViewUpdates(graph, graphViewStepWrites(taken, forward)), ...graphStepBlockWrites(graph, taken, forward)];
    page.setGraph((current) => graphAfterViewStep(current, taken, forward, madeBack));
    if (!forward && page.sent && !await page.sent()) return true;
    if (forward) {
      try {
        for (const [holder, ids] of pages.madeProperties) for (const id of ids) await page.restoreProperty(holder, id);
      } catch (error) {
        page.setGraph((current) => graphAfterViewStep(current, taken, false, [], made));
        throw error;
      }
    }
    let done = await page.commitViews(writes);
    for (const [holder, ids] of pages.madeProperties) if (done && !forward) done = await page.unmakeProperties(ids, holder);
    if (done && forward && made.length) await page.reread();
    return done;
  };
}

/**
 * The step on the views as the page now shows them, as it is taken back or
 * made again: only what the step changed goes back or comes again, so a
 * change since that is no step of its own stays (a timeline's table shown,
 * then its zoom changed, ⌘Z hides the table and keeps the zoom). A view the step made is taken as shown, a
 * copy's name and settings with it, so ⌘⇧Z brings it back whole; one it
 * deleted, back on the page, is taken as shown to delete again.
 */
export function graphViewStepAsShown(step: GraphViewStep, graph: ContentGraph): GraphViewStep {
  const views = step.views.map((change): GraphViewChange => {
    const { before, after } = change, shown = graph.views.find((view) => view.id === changeId(change));
    if (!after) return { before: shown ?? before! };
    if (!shown) return { before, after };
    if (!before) return { before, after: shown };
    const properties = graph.properties.filter(({ dataSourceId }) => dataSourceId === shown.dataSourceId);
    return { before: viewWithChange(shown, after, before, properties), after: viewWithChange(shown, before, after, properties) };
  });
  // A dashboard it made goes with the widgets on it, those another person added too, and comes back with them.
  const made = new Set(views.flatMap(({ before, after }) => !before && after?.type === "dashboard" ? [after.id] : []));
  const taken = new Set(views.map(changeId));
  const onThem = made.size ? graph.views.filter((view) => made.has(String(view.config.dashboardViewId ?? "")) && !taken.has(view.id)) : [];
  return { ...step, views: [...views, ...onThem.map((after): GraphViewChange => ({ after }))] };
}

/**
 * The step on what still stands: a dashboard it changed that someone deleted since, a widget it changed that someone
 * took off, and any widget of a dashboard that is gone are left alone. Written back, the dashboard would come up empty
 * in everyone's tabs, naming widgets deleted with it, and the widget would stand in no row. A view that would go and
 * that someone deleted already is left too: refused, the step would stay on top and none before it could be taken
 * back. The step keeps them all (HeldViewStep), so it is made again whole.
 */
function graphViewStepStanding(step: GraphViewStep, graph: ContentGraph, forward: boolean): GraphViewStep {
  const shown = new Set(graph.views.map(({ id }) => id));
  // A dashboard the step makes or deletes whole comes and goes with its widgets.
  const whole = new Set(step.views.filter(({ before, after }) => !before || !after).map(changeId));
  return { ...step, views: step.views.filter((change) => {
    const { before, after } = change, owner = String((after ?? before!).config.dashboardViewId ?? "");
    if (owner && !shown.has(owner) && !whole.has(owner)) return false;
    if (!(forward ? after : before)) return shown.has(changeId(change));
    return !before || !after || shown.has(after.id) || !(owner || before.type === "dashboard" || after.type === "dashboard");
  }) };
}

/**
 * The view as shown, with each of its fields and settings that differ from `from` to `to` as `to` has them; a
 * setting naming many things, as its columns' order does, takes the change alone (viewSettingWithChange), and so
 * does a dashboard's layout, the widgets others placed since staying (dashboardLayoutWithChange). A view back from a
 * dashboard leaves its layout whole, the sizes others gave it with it.
 */
function viewWithChange(shown: GraphView, from: GraphView, to: GraphView, properties: readonly GraphProperty[]): GraphView {
  const changed = (base: Record<string, unknown>, a: Record<string, unknown>, b: Record<string, unknown>, value: (key: string) => unknown = (key) => b[key]) => {
    const next = { ...base };
    for (const key of changedKeys(a, b)) {
      const changedTo = value(key);
      if (changedTo === undefined) delete next[key];
      else next[key] = changedTo;
    }
    return next;
  };
  const { config, ...rest } = shown, { config: was, ...restWas } = from, { config: will, ...restWill } = to;
  const next = {
    ...changed(rest, restWas, restWill),
    config: changed(config, was, will, (key) => viewSettingWithChange(key, config[key], was[key], will[key], properties)),
  } as unknown as GraphView;
  if (to.type !== "dashboard") return withDashboardLayout(next, []);
  return shown.type === "dashboard"
    ? withDashboardLayout(next, dashboardLayoutWithChange(dashboardLayoutOf(shown), dashboardLayoutOf(from), dashboardLayoutOf(to))) : next;
}

/** The writes that take the step back (forward false) or make it again: views it made go, the others are written as they were. */
export function graphViewStepWrites(step: GraphViewStep, forward: boolean): GraphOperation[] {
  const gone = new Set(step.views.flatMap((change) => (forward ? change.after : change.before) ? [] : [changeId(change)]));
  return step.views.flatMap((change): GraphOperation[] => {
    const view = forward ? change.after : change.before;
    if (view) return [{ kind: "upsertView", view }];
    // A dashboard deleted takes its widgets with it.
    return gone.has(String((change.before ?? change.after)?.config.dashboardViewId ?? "")) ? []
      : [{ kind: "deleteView", viewDeletion: { id: changeId(change) } }];
  });
}

/** The blocks naming a view it deleted, written with the view each names once the step is taken back or made again. */
function graphStepBlockWrites(graph: ContentGraph, step: GraphViewStep, forward: boolean): GraphOperation[] {
  return blocksAfterStep(graph, step, forward).map(({ was, block }) => ({ kind: "upsertBlock", block: { ...blockInPlace(block), baseContent: was.content } }));
}

function blocksAfterStep(graph: ContentGraph, step: GraphViewStep, forward: boolean) {
  return (step.blocks ?? []).flatMap(({ id, before, after }) => {
    const was = graph.blocks.find((block) => block.id === id), viewId = forward ? after : before;
    return was && was.content.viewId !== viewId ? [{ was, block: { ...was, content: { ...was.content, viewId } } }] : [];
  });
}

/**
 * The page as the step taken back or made again shows it, drawn at the press
 * before the server has it, so ⌘⇧Z answers at once: its views, and made
 * again, the properties it made
 * (`madeBack`, as they were taken away), in their places; those named by
 * `gone` leave (a step made again that the server refused, drawn back).
 */
function graphAfterViewStep(
  graph: ContentGraph,
  step: GraphViewStep,
  forward: boolean,
  madeBack: readonly GraphProperty[] = [],
  gone: readonly string[] = [],
): ContentGraph {
  const views = graphViewsAfterStep(graph.views, step, forward);
  const kept = gone.length ? graph.properties.filter(({ id }) => !gone.includes(id)) : graph.properties;
  const back = forward ? madeBack.filter((made) => !kept.some(({ id }) => id === made.id)) : [];
  const named = new Map(blocksAfterStep(graph, step, forward).map(({ block }) => [block.id, block]));
  return { ...graph, views, ...(named.size ? { blocks: graph.blocks.map((block) => named.get(block.id) ?? block) } : {}), properties: back.length ? [...kept, ...back].sort(compareGraphOrder) : kept };
}

/** The page's views once the step is taken back or made again. */
function graphViewsAfterStep(views: readonly GraphView[], step: GraphViewStep, forward: boolean): GraphView[] {
  const stepped = new Map(step.views.map((change) => [changeId(change), forward ? change.after : change.before]));
  const placed = views.flatMap((view) => {
    if (!stepped.has(view.id)) return [view];
    const next = stepped.get(view.id);
    return next ? [next] : [];
  });
  const back = [...stepped.values()].filter((view): view is GraphView => !!view && !views.some(({ id }) => id === view.id));
  return [...placed, ...back];
}
