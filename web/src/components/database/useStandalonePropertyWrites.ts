import { useMemo, useRef, type Dispatch, type RefObject, type SetStateAction } from "react";
import { emptyContentGraph, type ContentGraph, type GraphOperation, type GraphProperty, type GraphRow, type GraphRowValue } from "@/contentGraph";
import type { DatabaseRowPageSnapshot } from "@/databaseRowPageWire.generated";
import { sendContentGraphChange } from "@/lib/contentGraphSend";
import { withoutDeletedProperties } from "@/lib/databaseDeletedProperties";
import { withSavedLeftEmpty } from "@/lib/computedLeftEmpty";
import { databasesAsked } from "@/lib/databasesComing";
import { propertyGiving, propertyGivingAsHeld } from "@/lib/propertyAccess";
import { withPropertyBases } from "@/lib/propertyBase";
import { propertyEditRecorder } from "@/lib/propertyEditRecorder";
import { propertiesStepped, recordPropertiesEdited } from "@/lib/propertyEditSteps";
import { rowsWhileTypeChanges } from "@/lib/propertyTypeChangeRows";
import type { DbProperty } from "@/lib/types";
import type { Session } from "@/types";
import { notePageHistoryStep, type NotedStep } from "../editor/pageUndo";
import { createPropertySteps, type PropertyStepPlace } from "../product/propertySteps";
import { databasesAskedBy } from "./computedReach";
import { graphRowPageAccess } from "./galleryViewModel";

/** The properties a row page read carries, as the row page draws them. */
export function standaloneRowProperties(snapshot: DatabaseRowPageSnapshot): GraphProperty[] {
  return snapshot.properties.map((property, index) => ({
    id: property.id,
    dataSourceId: snapshot.row.dataSourceId,
    type: property.type as GraphProperty["type"],
    name: property.name,
    position: property.position || `p${String(index).padStart(4, "0")}`,
    config: property.config ?? {},
    ...(property.access ? { access: property.access } : {}),
    ...(property.sprintManaged ? { sprintManaged: property.sprintManaged } : {}),
    ...(property.verificationPair ? { verificationPair: property.verificationPair } : {}),
    ...propertyGiving(property),
  }));
}

/** The row a row page read carries, as a database row. */
export function standaloneRow(snapshot: DatabaseRowPageSnapshot): GraphRow {
  return {
    id: snapshot.row.id,
    dataSourceId: snapshot.row.dataSourceId,
    subitemParentId: snapshot.row.subitemParentId,
    position: snapshot.row.position,
    icon: snapshot.row.icon,
    iconType: snapshot.row.iconType,
    archivedAt: snapshot.row.archivedAt || undefined,
    archivedBy: snapshot.row.archivedBy || undefined,
    createdAt: snapshot.row.createdAt || undefined,
    createdBy: snapshot.row.createdBy || undefined,
    updatedAt: snapshot.row.updatedAt || undefined,
    lastEditedBy: snapshot.row.lastEditedBy || undefined,
    values: snapshot.row.values as GraphRow["values"],
    ...graphRowPageAccess(snapshot.row),
  };
}

/** The row page as its database's page would hold it: its properties and its one row, for what steps through a database's. */
function graphOf(snapshot: DatabaseRowPageSnapshot | null): ContentGraph {
  return snapshot ? { ...emptyContentGraph, properties: standaloneRowProperties(snapshot), rows: [standaloneRow(snapshot)] } : emptyContentGraph;
}

/** The row page with the properties and the values the graph holds of it (graphOf). */
function withGraph(snapshot: DatabaseRowPageSnapshot, graph: ContentGraph): DatabaseRowPageSnapshot {
  const held = new Map(snapshot.properties.map((property) => [property.id, property]));
  return {
    ...snapshot,
    row: { ...snapshot.row, values: (graph.rows[0]?.values ?? snapshot.row.values) as DatabaseRowPageSnapshot["row"]["values"], emptyValues: graph.rows[0]?.emptyValues },
    properties: graph.properties.map(({ id, name, type, config, position }) => propertyGivingAsHeld(held.get(id),
      { ...held.get(id), id, name, type, config: config ?? {}, position })),
  };
}

/**
 * A row page as read, with the changes to its database's properties made
 * since: a property's new type shows its value as the type will keep it, as
 * a table's cells do till the server's answer, and a formula saved is empty
 * till the row is read again where it may read what the rules hide (withSavedLeftEmpty).
 */
function withPropertyChanges(snapshot: DatabaseRowPageSnapshot, operations: readonly GraphOperation[]): DatabaseRowPageSnapshot {
  const saved = operations.flatMap((operation) => operation.kind === "upsertProperty" ? [operation.property] : []);
  const [row] = rowsWhileTypeChanges([snapshot.row as unknown as { values: Record<string, GraphRowValue> }],
    snapshot.properties as unknown as GraphProperty[], saved);
  let properties = snapshot.properties;
  for (const operation of operations) {
    if (operation.kind === "deleteProperty" && operation.propertyDeletion) {
      properties = withoutDeletedProperties(properties, [operation.propertyDeletion.id]);
    } else if (operation.kind === "upsertProperty" && operation.property.dataSourceId === snapshot.row.dataSourceId) {
      const { id, name, type, config, position } = operation.property;
      const held = properties.find((property) => property.id === id);
      const changed = propertyGivingAsHeld(held, { ...held, id, name, type, config: config ?? {}, position });
      properties = properties.some((property) => property.id === id)
        ? properties.map((property) => property.id === id ? changed : property) : [...properties, changed];
    }
  }
  const changed = { ...snapshot, row: row as unknown as DatabaseRowPageSnapshot["row"], properties };
  return { ...changed, row: { ...changed.row, emptyValues: withSavedLeftEmpty(graphOf(snapshot), graphOf(changed)).rows[0]?.emptyValues } };
}

export type StandalonePropertyWrites = {
  /** Shows a change to the database's properties and sends it, saying so if the server refuses it; whether it was taken. */
  commit(operations: GraphOperation[]): Promise<boolean>;
  /** As `commit`, a refusal thrown for who asked to say. */
  write(operations: GraphOperation[]): Promise<void>;
};

/**
 * How a row page opened away from its database changes the database's
 * properties, for whoever may: through the page that holds the database,
 * every change by this one way — a line dragged, its name, type and showing,
 * an option, one made, copied or deleted. It shows at once, as from its
 * view, so the next one made builds on it, and its write follows the ones
 * before it; the row is read again once none is on its way (a read between
 * two writes would put an older setting back under the next), or at once on
 * a refusal. Kept for a server out of reach, it shows as made, which can't be
 * read again meanwhile.
 *
 * Each is a step of the row page's ⌘Z as it is sent, by a table's own rules
 * (propertyEditSteps.ts, propertySteps.ts): it takes back what it changed
 * alone, a line dragged or hidden with the value typed before it left.
 */
export function useStandalonePropertyWrites(input: {
  session: Session;
  rowId: string;
  /** The row page as it shows now. */
  shown(): DatabaseRowPageSnapshot | null;
  show: Dispatch<SetStateAction<DatabaseRowPageSnapshot | null>>;
  /** The properties of the databases it reads its values from, by database. */
  related(): Readonly<Record<string, DbProperty[]>>;
  /** The page's writes on their way, its values' among them. */
  writes: RefObject<{ pending: number }>;
  reload(): Promise<unknown>;
  /** Whether the page is still this row's, for this person. */
  isCurrent(): boolean;
  failed(error: unknown): void;
}): StandalonePropertyWrites {
  const latest = useRef(input);
  latest.current = input;
  const { isCurrent, rowId } = input;
  return useMemo(() => {
    const graph = () => graphOf(latest.current.shown());
    const place = (holder: string): PropertyStepPlace => ({ shown: rowId, holder, isCurrent });
    // The row is read again once nothing is on its way.
    const onItsWay = async <Value,>(task: () => Promise<Value>, readsAgain: () => boolean = () => true): Promise<Value> => {
      const queue = latest.current.writes.current;
      queue.pending += 1;
      try { return await task(); } finally {
        queue.pending -= 1;
        if (queue.pending === 0 && isCurrent() && readsAgain()) void latest.current.reload();
      }
    };
    const send = (holder: string, operations: GraphOperation[]) => {
      let kept = false;
      return onItsWay(async () => {
        const sent = await sendContentGraphChange(latest.current.session, holder, operations);
        kept = sent === "kept";
        if (typeof sent !== "string" && sent.propertyConversions?.length) steps.converted(place(holder), sent.propertyConversions, Promise.resolve());
      }, () => !kept);
    };
    const taken = (sending: Promise<void>) => sending.then(() => true, (error: unknown) => {
      latest.current.failed(error);
      return false;
    });
    const noted = new Map<string, NotedStep>();
    const record = (key: string, step: (forward: boolean) => Promise<boolean>) => {
      const note = notePageHistoryStep(rowId, key, (forward) => step(forward).catch((error: unknown) => {
        latest.current.failed(error);
        return false;
      }), undefined, true);
      if (note) noted.set(key, note);
    };
    const drop = (key: string, back?: boolean) => {
      noted.get(key)?.drop(back);
      noted.delete(key);
    };
    const steps = createPropertySteps({
      get session() { return latest.current.session; },
      graph, record, drop,
      setGraph: (update) => latest.current.show((current) => {
        const made = graphOf(current);
        return current && withGraph(current, withSavedLeftEmpty(made, update(made)));
      }),
      commit: (holder, operations) => taken(send(holder, operations)),
      // What a step sends is read again as the last of it is answered (onItsWay).
      holding: (_pageId, task) => onItsWay(task), reread: () => Promise.resolve(null),
    });
    const recordEdits = propertyEditRecorder({
      record, drop, isLatest: (key) => noted.get(key)?.latest() ?? false,
      step: (from, to) => {
        const holder = latest.current.shown()?.row.containerPageId, properties = propertiesStepped(graph().properties, from, to);
        return holder && properties.length ? taken(put(holder, properties.map((property) => ({ kind: "upsertProperty", property })))) : Promise.resolve(true);
      },
    });
    // Each goes with what the page showed of it, so the server keeps what someone else changed in it since (propertyBase.ts).
    const put = (holder: string, operations: GraphOperation[]) => {
      const written = withPropertyBases(graph(), operations);
      // A formula or rollup that begins to read another database waits for the read after it (lib/databasesComing.ts).
      databasesAsked(rowId, databasesAskedBy(graph(), operations, latest.current.related()));
      latest.current.show((current) => current && withPropertyChanges(current, operations));
      return send(holder, written);
    };
    const write = (operations: GraphOperation[]) => {
      const holder = latest.current.shown()?.row.containerPageId;
      if (!holder) return Promise.resolve();
      const made = graph();
      const withdraw = recordPropertiesEdited(recordEdits, made, operations.flatMap((operation) => operation.kind === "upsertProperty" ? [operation.property] : []));
      const sending = put(holder, operations);
      steps.sent(place(holder), operations, made, sending.then(() => true, () => false));
      void sending.catch(() => withdraw?.());
      return sending;
    };
    return { commit: (operations) => taken(write(operations)), write };
  }, [isCurrent, rowId]);
}
