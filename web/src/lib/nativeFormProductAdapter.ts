import type { ProductStatusSink } from "@/lib/productStatus";
import type { Dispatch, SetStateAction } from "react";
import { i18next } from "@/i18n";
import { api } from "@/api";
import {
  createGraphProperty,
  type ContentGraph,
  type GraphDataSource,
  type GraphOperation,
  type GraphProperty,
  type GraphValueType,
  type GraphView,
} from "@/contentGraph";
import { viewTakingForm } from "@/lib/formSaveEntry";
import { sendFormSave } from "@/lib/formSaveKept";
import { createNativeFormService } from "@/lib/nativeFormService";
import { graphOperationsAuthorityPageId, persistGraphOperationRuns } from "@/lib/nativeGraphAuthority";
import { madePropertyViews } from "@/lib/madePropertyViews";
import { pageLeaving } from "@/lib/pageLeaving";
import type { Session } from "@/types";

type NativeFormProductAdapterOptions = {
  graph: ContentGraph;
  /** The graph as drawn, which a new property is placed among (pageGraphStore drawn). */
  readGraph?: () => ContentGraph;
  pageId: string | null;
  persistGraphOperations: (
    pageId: string,
    operations: GraphOperation[],
    madeOn?: ContentGraph,
  ) => Promise<boolean>;
  session: Session;
  setGraph: Dispatch<SetStateAction<ContentGraph>>;
  setMessage: ProductStatusSink;
};

// Properties shown before the server has them (addGraphProperty): a form
// saved meanwhile names its new questions' properties, so it goes once they
// are written, whichever adapter made them (one is made again as the graph's
// properties change).
const propertiesBeingSaved = new Set<Promise<boolean>>();

/**
 * Waits for the properties made here to be written, for a setting that names
 * them — a form's questions, a task database's roles (2026-11-13: turning a
 * database into a task database named its new 담당자 and 마감일 before the
 * server had them, and was refused). Says whether any were still being saved.
 */
export async function afterMadePropertiesSaved(): Promise<boolean> {
  if (propertiesBeingSaved.size === 0) return false;
  await Promise.allSettled(propertiesBeingSaved);
  return true;
}

export function createNativeFormProductAdapter({
  graph,
  readGraph,
  pageId,
  persistGraphOperations,
  session,
  setGraph,
  setMessage,
}: NativeFormProductAdapterOptions) {
  const service = createNativeFormService(api, () => session);
  const formService: typeof service = {
    ...service,
    configure: async (input) => {
      await afterMadePropertiesSaved();
      return service.configure(input);
    },
    // As the page goes nothing is waited for: it is written down behind what the outbox holds.
    save: async (input, onKept) => {
      if (propertiesBeingSaved.size > 0 && !pageLeaving()) await afterMadePropertiesSaved();
      return sendFormSave(session, input, onKept);
    },
  };
  // Properties made here that this graph doesn't hold yet, so one made right
  // after another comes after it rather than in the same place.
  const made: GraphProperty[] = [];

  async function addGraphProperty(
    source: GraphDataSource,
    type: GraphValueType,
    name: string,
    config: Record<string, unknown> = {},
    /** The view it was made from, by ID. */
    from?: string,
    /** That view as it shows the property made, written with it: a calendar dated by it. */
    place?: (made: GraphProperty) => GraphView,
  ): Promise<GraphProperty | null> {
		const authorityPageId = source.pageId ?? pageId;
		if (!authorityPageId) return null;
    const drawn = readGraph?.() ?? graph;
    // Placed after every property known here — the page's, the ones drawn
    // and those made here — so it never takes the place of one made just
    // before it another way (a column's copy), which the page's may not hold yet.
    const known = new Map([...graph.properties, ...drawn.properties, ...made]
      .filter((property) => property.dataSourceId === source.id).map((property) => [property.id, property]));
    const created = createGraphProperty(
      [...known.values()],
      source.id,
      type,
      name,
      config,
    );
    // Made from a view, it stays out of the source's other tables and out of
    // the tables views in other layouts left behind, the one it was made from
    // too, as one made there any other way does (madePropertyViews), written
    // with it: a linked database's views on this page go first, naming it
    // before its source has it. The screen that made it places it in that
    // view, with it (`place`) or after it.
    const views = madePropertyViews(drawn, pageId, [created.property], { from, shown: place?.(created.property) });
    const shown: GraphOperation[] = views.map((view) => ({ kind: "upsertView", view }));
    const together = shown.length ? graphOperationsAuthorityPageId(drawn, pageId, [...created.operations, ...shown]) : authorityPageId;
    // Shown at once and saved behind it, as a setting is (a press answers on the
    // next frame); one the server refuses
    // goes as the page is read again. Shown once saved, a form's new question
    // took 208 ms on a NAS's 100 ms round trip (2026-11-13).
    const saved = together ? persistGraphOperations(together, [...created.operations, ...shown])
      : persistGraphOperationRuns(drawn, pageId, [...shown, ...created.operations], persistGraphOperations);
    propertiesBeingSaved.add(saved);
    void saved.then((written) => {
      if (written) setMessage(i18next.t("databaseView:status.saved"));
    }, () => undefined).finally(() => propertiesBeingSaved.delete(saved));
    made.push(created.property);
    setGraph((current) => ({
      ...current,
      properties: [...current.properties, created.property],
      views: views.length ? current.views.map((view) => views.find((next) => next.id === view.id) ?? view) : current.views,
    }));
    return created.property;
  }

  // The form alone, over the view as it stands by now: a builder left may
  // hear its saving answered with the view renamed since, or another page open.
  function applyConfiguredFormView(view: GraphView) {
    setGraph((current) => current.views.some((item) => item.id === view.id)
      ? { ...current, views: current.views.map((item) => item.id === view.id ? viewTakingForm(item, view) : item) } : current);
  }

  return { addGraphProperty, applyConfiguredFormView, formService };
}
