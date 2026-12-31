import * as Y from "yjs";
import { api } from "@/api";
import { planPastedBlocks } from "@/components/editor/pastedBlocksPlan";
import type { PastedBlock } from "@/components/editor/markdownPaste";
import { ROWS_COPIED_EVENT, copyPositions, rowOrderWithCopies, viewKeepsOwnRowOrder, viewOrderIds, type CopiesPlace, type PastedPlace } from "@/components/database/viewRowOrder";
import { emptyContentGraph, type GraphDataSource, type GraphRow, type GraphView } from "@/contentGraph";
import type { DatabaseRowPagePresentationInput } from "@/databaseRowPageWire.generated";
import { i18next } from "@/i18n";
import { bytesToBase64 } from "@/lib/collaborationCrdtCodec";
import { setBlockRichTexts } from "@/lib/collaborativeText";
import { copiesOnTheirWay, withCopiesOnTheirWay } from "@/lib/copiesOnTheirWay";
import { cutLeftWords, holdCutPaste, inCutsTurn } from "@/lib/cutPastes";
import { graphChangeParts } from "@/lib/graphChangeParts";
import { graphPositionBetween } from "@/lib/graphPosition";
import { rowMadeTimes } from "@/lib/graphRowsMadeHere";
import { newId } from "@/lib/ids";
import { rowsWithinLimits } from "@/lib/nativeGraphAuthority";
import { keptViewRows, saveViewShown, viewShown } from "@/lib/nativeRowMoveSteps";
import { bringCutRowIn, cutHere, cutRowAt, rowAsTrashed, type CutRowIn } from "@/lib/nativeTableCutRows";
import type { RowStep, RowStepOptions } from "@/lib/nativeTableRowSteps";
import { duplicateNativePage, pageCopyId, pageCopyTitle } from "@/lib/pageDuplicationService";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { keepRowBodyMadeHere, makeRowHere } from "@/lib/rowMadeHere";
import { holdRowsGone, withoutRows, withRowsAsDrawn } from "@/lib/rowsShownAtPress";
import { sendRowPresentation } from "@/lib/rowValuesKept";
import { spansToPlainText, type TextSpan } from "@/lib/types";
import { sentUntilAnswered } from "@/lib/unansweredRequests";

// What is pasted among a database's rows beside copies of its own
// (nativeTableRowCopies.ts): a page or another database's item copied, which
// comes as a copy of it, one cut, which comes itself (nativeTableCutRows.ts),
// and a line of a page, whose words are a new row's name and what it held its
// body. They show at the press in their places and chosen, under the IDs the
// server gives them, and are made behind, one refused stopping none after it;
// all of it is one step of the page's ⌘Z.

/** One row a paste puts in, its body and look beside it. */
export type RowPutIn = { kind: "copy" | "cut"; pageId: string; title: string }
  | { kind: "line"; name: TextSpan[]; body: readonly PastedBlock[]; checked?: boolean; icon?: Pick<DatabaseRowPagePresentationInput, "icon" | "iconType"> };

/** How many blocks a line's row takes as it is made (maxGraphMutationOperations). */
const BODY_BLOCKS = 1000;
/** How many rows made together one change carries, as a paste's rows do (nativeTableRowSteps.ts). */
const ROWS_IN_ONE_CHANGE = 200;

type Line = Extract<RowPutIn, { kind: "line" }>;
type LineBody = { blocks: GraphRowBody["blocks"]; words: Uint8Array };
type GraphRowBody = Pick<ReturnType<typeof planPastedBlocks>["graph"], "blocks">;

function bodyOf(line: Line): LineBody | null {
  if (!line.body.length) return null;
  const plan = planPastedBlocks(emptyContentGraph, null, line.body), document = new Y.Doc();
  setBlockRichTexts(document, plan.texts);
  const words = Y.encodeStateAsUpdate(document);
  document.destroy();
  return { blocks: plan.graph.blocks, words };
}

/** Whether every line of a paste is one a row can be made with. */
export const linesFit = (rows: readonly RowPutIn[]) => rows.every((row) => row.kind !== "line" || countOf(row.body) <= BODY_BLOCKS);
const countOf = (blocks: readonly PastedBlock[]): number => blocks.reduce((count, block) => count + 1 + countOf(block.children ?? []), 0);

/** Places after the last of a database's rows. */
function placesAfterAll(rows: readonly GraphRow[], count: number) {
  let last = rows.reduce<string | undefined>((max, { position }) => max === undefined || position > max ? position : max, undefined);
  return Array.from({ length: count }, () => (last = graphPositionBetween(last, undefined)));
}

export type RowsPutIn = (source: GraphDataSource, things: readonly RowPutIn[], inView: GraphView | undefined, place: CopiesPlace | PastedPlace | undefined,
  chosen: readonly string[]) => Promise<string[]>;

export function createTableRowsPasted({ graph, pageId, persist, rereadGraph, session, setGraph, setMessage, recordRows, workspaceId, store }: RowStepOptions): { putRowsIn: RowsPutIn } {
  return {
    /** Puts the rows in below those `chosen`, where `place` says (copiesPlace), and says which they are. */
    async putRowsIn(source, things, inView, place, chosen) {
      const title = graph.properties.find((property) => property.dataSourceId === source.id && property.type === "title");
      if (!session || !pageId || !rereadGraph || !title || !things.length) return [];
      const requests = things.map(() => newId()), rows = graph.rows.filter(({ dataSourceId }) => dataSourceId === source.id);
      const ids = await Promise.all(things.map((thing, index) => thing.kind === "line" ? newId() : thing.kind === "cut" ? thing.pageId
        : pageCopyId(session.user.id, thing.pageId, requests[index]!)));
      const saved = inView && (viewShown(graph, inView.id) ?? inView), keepsOrder = Boolean(saved && viewKeepsOwnRowOrder(saved.config)), lastId = chosen.at(-1) ?? "";
      const positions = (keepsOrder ? null : copyPositions(rows, things.length, lastId, place)) ?? placesAfterAll(rows, things.length);
      const checked = graph.properties.find((property) => property.dataSourceId === source.id && property.type === "checkbox"
        && property.name === i18next.t("databaseView:automationTriggerCheckbox.checked"));
      const left = new Set<string>(), now = new Date().toISOString(), bodies = things.map((thing) => thing.kind === "line" ? bodyOf(thing) : null);
      const drawn = things.map((thing, index): GraphRow => {
        const words = thing.kind === "line" ? thing.name : undefined, name = words ? spansToPlainText(words) : thing.kind === "copy" ? pageCopyTitle(thing.title) : "title" in thing ? thing.title : "";
        const was = thing.kind === "cut" ? rowAsTrashed(thing.pageId) : undefined, values: GraphRow["values"] = { [title.id]: { type: "title", value: name,
          ...(words?.some((span) => Object.keys(span).length > 1) ? { spans: words as NonNullable<GraphRow["values"][string]>["spans"] } : {}) } };
        if (thing.kind === "line" && thing.checked) {
          if (checked) values[checked.id] = { type: "checkbox", value: true };
          else left.add(String(i18next.t("databaseView:automationTriggerCheckbox.checked")));
        }
        const held = was?.dataSourceId === source.id ? was.values : values;
        const [row] = rowsWithinLimits(graph, [{ id: ids[index]!, dataSourceId: source.id, subitemParentId: null, position: positions[index]!, values: held }]);
        return { ...row!, ...(was ? { icon: was.icon, iconType: was.iconType, cover: was.cover, hasContent: was.hasContent } : {}),
          ...(thing.kind === "line" ? { hasContent: Boolean(bodies[index]), ...thing.icon } : {}),
          ...(was?.createdAt ? { createdAt: was.createdAt, ...(was.madeAt ? { madeAt: was.madeAt } : {}), updatedAt: now } : rowMadeTimes(now, index)),
          createdBy: was?.createdBy ?? session.user.id, lastEditedBy: session.user.id } as GraphRow;
      });

      // The view's own order takes them where they show, written with them.
      const viewWrites = { graph, pageId, persist, setGraph };
      const placedView = keepsOrder && saved ? { ...saved, config: { ...saved.config, rowOrder: rowOrderWithCopies(
        viewOrderIds(keptViewRows(saved.id) ?? rows, saved.config).filter((id) => !ids.includes(id)), ids, place, lastId, (saved.config.rowOrder as unknown[]).length === 0) } } : null;
      const idsOf = (kind: RowPutIn["kind"]) => new Set(ids.filter((_, index) => things[index]!.kind === kind)), lines = idsOf("line"), copies = idsOf("copy"), cutIds = idsOf("cut");
      const answered = copiesOnTheirWay(drawn.filter(({ id }) => copies.has(id)));
      setGraph((current) => withCopiesOnTheirWay(withRowsAsDrawn(drawn.filter(({ id }) => !copies.has(id)))(current)));
      // One cut is read from the server as it comes, so it isn't one still to be made there: it is held as drawn over every read meanwhile.
      const cutHolds = new Map([...cutIds].map((id) => [id, holdRowsGone(store ?? null, drawn.filter((row) => row.id === id), true, true)]));
      if (placedView) void saveViewShown(viewWrites, placedView).catch(() => false);
      const cut: CutRowIn[] = [], made = ids.filter((_, index) => things[index]!.kind !== "cut");
      let over: () => void = () => undefined;
      const step: RowStep = { key: `rows/pasted/${newId()}`, kind: "copied", rowIds: made, from: [...chosen], cut, dataSourceId: source.id, settled: new Promise((resolve) => { over = resolve; }),
        ...(placedView ? { view: { id: placedView.id, rowIds: ids, before: (saved!.config.rowOrder as unknown[]).map(String), after: placedView.config.rowOrder.map(String) } } : {}) };
      const drop = recordRows?.(step);
      window.dispatchEvent(new CustomEvent(ROWS_COPIED_EVENT, { detail: { from: chosen, copies: ids } }));

      const gone = (id: string) => {
        answered([id]);
        cutHolds.get(id)?.(true);
        setGraph(withoutRows(new Set([id])));
        Object.assign(step, { rowIds: step.rowIds.filter((other) => other !== id) });
      };
      // The lines' rows are made here first, their bodies and marks with them (rowMadeHere.ts), a change's worth at a time.
      const linesMade = graphChangeParts(drawn.filter(({ id }) => lines.has(id)).map((row) => ({ kind: "upsertRow" as const,
        row: { id: row.id, dataSourceId: row.dataSourceId, subitemParentId: null, position: row.position, values: row.values } })), ROWS_IN_ONE_CHANGE).map((part) => {
        let sent: Promise<boolean> | undefined;
        return Promise.all(part.flatMap((operation) => operation.kind === "upsertRow" ? [operation.row] : []).map((row) => {
          const { id } = row, body = bodies[ids.indexOf(id)];
          const { saved: took } = makeRowHere(row, session.user.id, () => (sent ??= Promise.resolve().then(() => persist(part))), () => gone(id),
            body ? { blocks: body.blocks, words: bytesToBase64(body.words) } : undefined);
          if (body) void keepRowBodyMadeHere(session, id, body.blocks, body.words);
          return took;
        })).then((took) => took.every(Boolean));
      });
      things.forEach((thing, index) => { if (thing.kind === "line" && thing.icon) void sendRowPresentation(session, ids[index]!, thing.icon, pageId).catch(() => undefined); });

      void (async () => {
        const cuts = holdCutPaste(session, things.flatMap((thing) => thing.kind === "cut" ? [{ kind: "page" as const, id: thing.pageId }] : []));
        let refused: unknown = (await Promise.all(linesMade)).every(Boolean) ? null : new Error("The pasted lines were not all made as rows.");
        let cutLeft = false;
        const copied = async (from: string, index: number) => {
          const page = await sentUntilAnswered(() => api.readPage(session, from));
          if (page.inTrash) throw new Error("The page copied is in the trash.");
          const elsewhere = workspaceId && page.workspaceId !== workspaceId ? { workspaceId } : {};
          const copy = await duplicateNativePage(session, page, new AbortController().signal, { requestId: requests[index], ...elsewhere,
            database: { dataSourceId: source.id, position: positions[index]! } });
          for (const { name } of copy.leftProperties ?? []) left.add(name);
          return copy.targetRootPageId;
        };
        for (const [index, thing] of things.entries()) {
          const id = ids[index]!;
          try {
            // The server copies a page once at a time: pasted twice at once, its second copy waits for the first.
            if (thing.kind === "copy") await inCutsTurn(thing.pageId, () => copied(thing.pageId, index));
            else if (thing.kind === "cut") {
              await inCutsTurn(id, async () => {
                const came = await bringCutRowIn(session, id, { dataSourceId: source.id, position: positions[index]!, workspaceId });
                cuts.came(id);
                if (!came) { // Pasted already, or back since: a copy of it comes.
                  gone(id);
                  Object.assign(step, { rowIds: [...step.rowIds, await copied(id, index)] });
                  return;
                }
                for (const name of came.left) left.add(name);
                cut.push(came.cut);
                if (cutHere(came.cut, source.id) && !keepsOrder) await persist([{ kind: "upsertRow", row: cutRowAt(came.cut, positions[index]!) }]);
              });
            }
          } catch (error) { refused ??= error; cutLeft ||= thing.kind === "cut"; gone(id); }
          answered([id]);
        }
        // One cut that couldn't come is where it was cut from: put back there now, or already as its move here was refused.
        const back = await cuts.putBack().catch(() => null) ?? (cutLeft ? "back" : null);
        if (!step.rowIds.length && !cut.length) drop?.();
        await rereadGraph(pageId).catch(() => false);
        for (const release of cutHolds.values()) release();
        over();
        if (back) setMessage(cutLeftWords(back), "error");
        else if (refused) setMessage(heldRefusalReason(refused) || i18next.t("databaseView:pasteRowsRefused"), "error");
        else if (left.size) setMessage(i18next.t("databaseView:pasteRowsLeft", { count: left.size, names: [...left].join(", ") }), "default");
      })();
      return ids;
    },
  };
}
