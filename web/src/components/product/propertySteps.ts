import { api } from "@/api";
import { graphViewUpdates, type ContentGraph, type GraphOperation, type GraphProperty, type GraphView } from "@/contentGraph";
import type { DatabasePropertyConversion } from "@/databasePropertyConversionWire.generated";
import { noteRowPropertiesRedone } from "@/components/database/rowPropertyRedo";
import { restoreDatabaseProperty, withoutDeletedProperties } from "@/lib/databaseDeletedProperties";
import {
  propertiesChangedAlongside, propertiesKept, propertiesMadeAsSteps, putPropertiesBack, withPropertiesKept, type PropertiesKept,
} from "@/lib/graphPropertySteps";
import { propertyAsShown } from "@/lib/propertyBase";
import { relatedChoicesOf, type RelatedChoices } from "@/lib/relatedPropertyDeletion";
import type { ToastAction } from "@/lib/toastStackView";
import { viewsShownAgain, viewsShownBy } from "@/lib/viewShownFallback";
import type { Session } from "@/types";

// After a property type change converts cells, the editor offers to undo
// it for the recovery period.
export type PropertyConversionNotice = {
  notify: (message: string, tone?: "default" | "success" | "error", action?: ToastAction) => void;
  labels: { changed: string; undo: string; restored: string; restoreFailed: string };
};

type Step = (forward: boolean) => Promise<boolean>;

/** Where a write to properties went: the page whose ⌘Z takes its step, and the page holding them (a linked database's on its source's). */
export type PropertyStepPlace = { shown: string; holder: string; isCurrent(): boolean };

/** What the steps read, show and write through (useContentGraphWrites). */
type PropertyStepPage = {
  session: Session;
  graph(): ContentGraph;
  setGraph(update: (graph: ContentGraph) => ContentGraph): void;
  /** Writes in the order made, with no step of their own. */
  commit(pageId: string, operations: GraphOperation[]): Promise<boolean>;
  /** The page's reads wait for the task (the coordinator's `holding`). */
  holding<Value>(pageId: string, task: () => Promise<Value>): Promise<Value>;
  reread(pageId: string): Promise<ContentGraph | null>;
  record?(key: string, step: Step): void;
  /** Takes a step out of the history; `taken`, it stands to be made again (NativeEditorHistoryScope). */
  drop?(key: string, taken?: boolean): void;
  notice?: PropertyConversionNotice;
};

/** A change of properties' types as sent, and what brings it back and makes it again. */
type TypeChange = {
  key: string;
  ids: readonly string[];
  holder: string;
  /** Whether the server took it as last sent. */
  written: Promise<boolean>;
  /** The conversions it made there, once its answer names any. */
  conversions?: Promise<DatabasePropertyConversion[]>;
  /** Whether it stands, not taken back; and whether the notice offering that was given. */
  made: boolean;
  offered?: boolean;
  back(): Promise<boolean>;
};

let stepsSent = 0;

/**
 * The steps of the page's ⌘Z that changes to a database's properties are:
 * one deleted comes back, one made goes, one given another type takes its
 * own back with its cells. Each is in the history from the moment it is
 * sent, so a ⌘Z pressed right after the change takes that back and not what
 * came before it; one the server refuses leaves the history again. Taken
 * either way it draws at its press what the page last showed of the
 * property, its cells with it, and the server is told behind it: waiting for
 * the server's answer and then for the whole page to be read again, a
 * column came back seconds after the key on a slow server. What the server
 * makes otherwise (a name told apart, a cell someone else changed) comes as
 * the page is read again, and a step it refuses draws the page back and
 * says why.
 */
export function createPropertySteps(page: PropertyStepPage) {
  // Type changes on their way, oldest first: an answer's conversions are the first's that names their properties.
  const typing: TypeChange[] = [];

  const show = (place: PropertyStepPlace, update: (graph: ContentGraph) => ContentGraph) => {
    if (place.isCurrent()) page.setGraph(update);
  };
  const without = (place: PropertyStepPlace, ids: readonly string[]) => show(place, (graph) => ({
    ...graph, properties: withoutDeletedProperties(graph.properties, ids),
  }));
  // Reads of the page holding them and of the page shown wait: one between the step and the server's having it would draw the page before it.
  const holding = <Value,>(place: PropertyStepPlace, task: () => Promise<Value>) => page.holding(place.holder,
    place.shown === place.holder ? task : () => page.holding(place.shown, task));

  // Gone from the screen at once, as a property deleted from its menu is, with the other of a Verification's pair.
  // A two-way relation goes again as it went, with or without its other side.
  function deleteProperties(place: PropertyStepPlace, ids: readonly string[], related: RelatedChoices = {}) {
    without(place, ids);
    return page.commit(place.holder, ids.map((id) => ({
      kind: "deleteProperty", propertyDeletion: related[id] ? { id, relatedProperty: related[id] } : { id },
    })));
  }

  // The properties a change made, gone as it is taken back: no one deleted them, so Deleted properties doesn't list them.
  function unmakeProperties(place: PropertyStepPlace, ids: readonly string[]) {
    without(place, ids);
    return page.commit(place.holder, ids.map((id) => ({ kind: "deleteProperty", propertyDeletion: { id, undone: true } })));
  }

  // Back as kept, at once. A view that took its fallback once shown meanwhile groups or dates
  // by the property again, one ⌘Z giving back both; `views` are the views on it before it went.
  async function bringBack(place: PropertyStepPlace, ids: readonly string[], kept: PropertiesKept, views: readonly GraphView[] = [], gone: Promise<boolean> | null = null) {
    show(place, (graph) => withViewsShownAgain(withPropertiesKept(graph, kept), views));
    try {
      await holding(place, async () => {
        if (gone && !await gone) return;
        for (const id of ids) await restoreDatabaseProperty(page.session, place.holder, id, true);
      });
    } catch (error) {
      without(place, kept.properties.map(({ id }) => id));
      throw error;
    }
    const read = place.isCurrent() ? page.reread(place.shown) : Promise.resolve(null);
    if (!views.length) return true;
    const now = await read, again = now ? viewsShownAgain(views, now.views) : [];
    if (!now || !again.length) return true;
    show(place, (graph) => withViewsShownAgain(graph, views));
    await page.commit(place.shown, graphViewUpdates(now, again.map((view) => ({ kind: "upsertView" as const, view }))));
    return true;
  }

  function deleted(place: PropertyStepPlace, operations: readonly GraphOperation[], ids: string[], graph: ContentGraph, written: Promise<boolean>) {
    const left = new Set(withoutDeletedProperties(graph.properties, ids).map(({ id }) => id));
    const kept = propertiesKept(graph, graph.properties.flatMap(({ id }) => left.has(id) ? [] : [id]));
    const views = viewsShownBy(graph.views, ids), related = relatedChoicesOf(operations);
    let gone = written;
    return {
      key: `property-delete/${ids.join(",")}/${++stepsSent}`,
      step: (forward: boolean) => forward ? (gone = deleteProperties(place, ids, related)) : bringBack(place, ids, kept, views, gone),
    };
  }

  function made(place: PropertyStepPlace, operations: readonly GraphOperation[], ids: string[], graph: ContentGraph, written: Promise<boolean>) {
    const beside = propertiesChangedAlongside(graph, operations);
    const put = (properties: readonly GraphProperty[], from: readonly GraphProperty[]) => putPropertiesBack(properties, from,
      (update) => show(place, update), (writes) => page.commit(place.holder, writes));
    let kept: PropertiesKept = { properties: [], cells: new Map() };
    return {
      key: `property-create/${ids.join(",")}/${++stepsSent}`,
      step: async (forward: boolean) => {
        if (!forward) {
          kept = propertiesKept(page.graph(), ids);
          without(place, ids);
          return holding(place, async () => !await written || await unmakeProperties(place, ids) && put(beside.before, beside.after));
        }
        await bringBack(place, ids, kept);
        noteRowPropertiesRedone(ids);
        return put(beside.after, beside.before);
      },
    };
  }

  // The type and settings the server gives back are the property's as they were, under the name and in the place it has now.
  const asTyped = (graph: ContentGraph, { properties, cells }: PropertiesKept): PropertiesKept => ({ cells, properties: properties.flatMap((property) => {
    const now = graph.properties.find(({ id }) => id === property.id);
    return now ? [{ ...property, name: now.name, position: now.position }] : [];
  }) });

  function retyped(place: PropertyStepPlace, changed: readonly GraphProperty[], graph: ContentGraph, written: Promise<boolean>) {
    const ids = changed.map(({ id }) => id), before = propertiesKept(graph, ids);
    let after: PropertiesKept = { properties: changed, cells: new Map() };
    const change: TypeChange = { key: `property-type/${ids.join(",")}/${++stepsSent}`, ids, holder: place.holder, written, made: true, back };
    const send = (properties: readonly GraphProperty[]) => page.commit(place.holder,
      properties.map((property) => ({ kind: "upsertProperty", property: propertyAsShown(property) })));
    const drawn = (kept: PropertiesKept) => show(place, (current) => withPropertiesKept(current, asTyped(current, kept)));
    // The cells kept from before the change come back on the server; a change it converted nothing for is written back as it was, which gives them back too.
    async function back() {
      if (!change.made) return true;
      after = propertiesKept(page.graph(), ids);
      change.made = false;
      drawn(before);
      const returned = () => { change.made = true; drawn(after); };
      let taken: boolean;
      try {
        taken = await holding(place, async () => {
          if (!await change.written) return true;
          const converted = await change.conversions ?? [];
          for (const { id, propertyId } of converted) await api.restoreDatabasePropertyConversion(page.session, place.holder, propertyId, id);
          if (converted.length) await api.drainDatabasePropertyConversions(page.session, place.holder, converted.map(({ propertyId }) => propertyId));
          const left = asTyped(page.graph(), before).properties.filter(({ id }) => !converted.some(({ propertyId }) => propertyId === id));
          return !left.length || send(left);
        });
      } catch (error) {
        returned();
        throw error;
      }
      // A write refused said why itself.
      if (!taken) returned();
      else if (place.isCurrent()) void page.reread(place.shown);
      return taken;
    }
    async function again() {
      if (change.made) return true;
      change.made = true;
      drawn(after);
      sent(change, send(asTyped(page.graph(), after).properties));
      const taken = await change.written;
      if (!taken) change.made = false;
      return taken;
    }
    sent(change, written);
    return { key: change.key, step: (forward: boolean) => forward ? again() : back() };
  }

  function sent(change: TypeChange, written: Promise<boolean>) {
    change.written = written;
    change.conversions = undefined;
    typing.push(change);
    const answered = () => { typing.splice(typing.indexOf(change), 1); };
    void written.then(answered, answered);
  }

  return {
    unmakeProperties,
    holding,
    /**
     * A person's write, as it is sent: the properties it deletes, makes and gives another type are each a step from now.
     * `graph` is the page it was made on, and `written` whether the server took it.
     */
    sent(place: PropertyStepPlace, operations: readonly GraphOperation[], graph: ContentGraph, written: Promise<boolean>) {
      if (!page.record) return;
      const ids = operations.flatMap((operation) => operation.kind === "deleteProperty" && operation.propertyDeletion ? [operation.propertyDeletion.id] : []);
      const newIds = propertiesMadeAsSteps(graph, operations);
      const types = operations.flatMap((operation) => operation.kind === "upsertProperty"
        && graph.properties.some(({ id, type }) => id === operation.property.id && type !== operation.property.type) ? [operation.property] : []);
      const steps = [
        ...(ids.length ? [deleted(place, operations, ids, graph, written)] : []),
        ...(newIds.length ? [made(place, operations, newIds, graph, written)] : []),
        ...(types.length ? [retyped(place, types, graph, written)] : []),
      ];
      for (const { key, step } of steps) {
        page.record(key, step);
        void written.then((taken) => { if (!taken) page.drop?.(key); });
      }
    },
    /**
     * A write's answer named properties whose cells the server converted: the change that did it takes them back
     * next, and the page, read again, offers that in a notice while it stands. Whether to read the page is the caller's.
     */
    converted(place: PropertyStepPlace, propertyIds: readonly string[], read: Promise<unknown>) {
      const change = typing.find(({ holder, ids }) => holder === place.holder && propertyIds.some((id) => ids.includes(id)));
      if (!change) return;
      const conversions = Promise.all(propertyIds.map((id) => api.readDatabasePropertyConversion(page.session, place.holder, id)))
        .then((answers) => answers.flatMap(({ conversion }) => conversion?.status === "completed" ? [conversion] : []), () => []);
      change.conversions = conversions;
      const { notice } = page;
      if (!notice || change.offered) return;
      change.offered = true;
      void Promise.all([read, conversions]).then(([, made]) => {
        if (!made.length || !change.made || !place.isCurrent()) return;
        notice.notify(notice.labels.changed, "default", { label: notice.labels.undo, onClick: async () => {
          try {
            if (!await change.back()) return;
            page.drop?.(change.key, true);
            notice.notify(notice.labels.restored);
          } catch {
            notice.notify(notice.labels.restoreFailed, "error");
          }
        } });
      });
    },
  };
}

function withViewsShownAgain(graph: ContentGraph, before: readonly GraphView[]): ContentGraph {
  const again = before.length ? viewsShownAgain(before, graph.views) : [];
  return again.length ? { ...graph, views: graph.views.map((view) => again.find(({ id }) => id === view.id) ?? view) } : graph;
}
