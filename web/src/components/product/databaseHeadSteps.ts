import type { ContentGraph, GraphBlock, GraphDataSource } from "@/contentGraph";
import { blockNameTarget, sourceNameTarget } from "@/lib/databaseNameTarget";
import { databaseOwnIcon, linkedDatabasePresentation, writtenInlineDatabaseName } from "@/lib/inlineDatabaseFullPage";
import type { NativeDatabaseViewProductAdapter } from "@/lib/nativeDatabaseViewProductAdapter";
import type { TitleValue } from "@/lib/titleMerge";
import type { TextSpan } from "@/lib/types";
import { noteNameTyped, type TypedName } from "../editor/nameRunSteps";
import { notePageHistoryStep } from "../editor/pageUndo";

type Head = Pick<NativeDatabaseViewProductAdapter, "changeTitle" | "changeIcon" | "changeCover" | "changeDescription" | "setLinkedPresentation" | "setPageNameSpans" | "setLocked">;
type Spans = GraphDataSource["titleSpans"];

const typedName = (title: string, spans: unknown): TypedName => ({ title, spans: (Array.isArray(spans) ? spans : []) as TextSpan[] });
const spelled = (spans: unknown) => typedName("", spans).spans.map(({ text }) => text).join("");

let steps = 0;

/**
 * A database's name, icon, cover, description and lock changed from any of its heads — in its page's body, opened
 * alone on its own page or in a peek, its rename box or its menu — are steps of the ⌘Z of the page holding it, noted
 * here where every one is written: an icon or a cover one each, a name or a description one for a run of typing
 * (noteNameTyped). A step writes on the database as the page holds it then.
 */
export function withDatabaseHeadSteps<Adapter extends Head>(adapter: Adapter, { pageId, readGraph }: { pageId: string | null; readGraph(): ContentGraph }): Adapter {
  if (!pageId) return adapter;
  const { changeTitle, changeIcon, changeCover, changeDescription, setLinkedPresentation, setPageNameSpans, setLocked } = adapter as Head;
  const sourceNow = (source: GraphDataSource) => readGraph().dataSources.find(({ id }) => id === source.id) ?? source;
  const blockNow = (block: GraphBlock) => readGraph().blocks.find(({ id }) => id === block.id) ?? block;
  const note = (step: (forward: boolean) => unknown) => {
    notePageHistoryStep(pageId, `database-head:${pageId}:${++steps}`, async (forward) => { step(forward); return true; });
  };
  return {
    ...adapter,
    changeTitle(source, title, spans, typedOn) {
      const nameNow = () => { const held = sourceNow(source); return typedName(held.title, held.titleSpans); }, held = nameNow();
      noteNameTyped(pageId, sourceNameTarget(source.id), typedOn ? typedName(typedOn.title, typedOn.spans) : held, typedName(title, spans ?? (title === held.title ? held.spans : [])),
        (name, on) => changeTitle(sourceNow(source), name.title, name.spans as Spans, on), { said: Boolean(typedOn), now: nameNow });
      return changeTitle(source, title, spans, typedOn);
    },
    changeIcon(source, icon) {
      const { icon: was, iconType } = sourceNow(source), before = { icon: was ?? "", iconType: iconType ?? "none" as const };
      note((forward) => changeIcon(sourceNow(source), forward ? icon : before));
      changeIcon(source, icon);
    },
    changeCover(source, change) {
      const held = sourceNow(source), before = { cover: held.cover ?? "", coverPosition: held.coverPosition ?? 50 };
      note((forward) => changeCover(sourceNow(source), forward ? change : before));
      changeCover(source, change);
    },
    changeDescription(source, change, typedOn) {
      const { description, descriptionSpans } = change;
      const wordsNow = () => { const held = sourceNow(source); return typedName(held.description ?? "", held.descriptionSpans); };
      if (description !== undefined) {
        noteNameTyped(pageId, `description:${source.id}`, typedOn ? typedName(typedOn.title, typedOn.spans) : wordsNow(), typedName(description, descriptionSpans),
          ({ title, spans }, on) => changeDescription(sourceNow(source), { description: title, descriptionSpans: spans.length ? spans as Spans : undefined }, on),
          { said: Boolean(typedOn), now: wordsNow });
      }
      changeDescription(source, change, typedOn);
    },
    setLinkedPresentation(block, change, typedOn) {
      const held = blockNow(block), own = linkedDatabasePresentation(held), { icon } = change;
      const nameNow = () => { const { title, titleSpans } = linkedDatabasePresentation(blockNow(block)); return typedName(title, titleSpans); };
      if (change.title !== undefined) {
        noteNameTyped(pageId, blockNameTarget(block.id), typedOn ? typedName(typedOn.title, typedOn.spans) : nameNow(),
          typedName(change.title, change.titleSpans ?? (change.title === own.title ? own.titleSpans : [])),
          (name, on) => setLinkedPresentation(blockNow(block), { title: name.title, titleSpans: name.spans as Spans }, on), { said: Boolean(typedOn), now: nameNow });
      }
      if (icon !== undefined) {
        const before = held.content.linkedDatabaseSource === true ? { icon: own.icon, iconType: own.iconType } : databaseOwnIcon(held);
        note((forward) => setLinkedPresentation(blockNow(block), { icon: forward ? icon : before }));
      }
      setLinkedPresentation(block, change, typedOn);
    },
    ...(setPageNameSpans ? { setPageNameSpans(block: GraphBlock, spans: Spans, typedOn?: TitleValue) {
      const nameNow = () => { const { pageTitleSpans } = blockNow(block).content; return typedName(spelled(pageTitleSpans), pageTitleSpans); };
      noteNameTyped(pageId, blockNameTarget(block.id), typedOn ? typedName(typedOn.title, typedOn.spans) : nameNow(), typedName(spelled(spans), spans),
        (name, on) => setPageNameSpans(blockNow(block), writtenInlineDatabaseName(name.title, name.spans, block), on), { said: Boolean(typedOn), now: nameNow });
      return setPageNameSpans(block, spans, typedOn);
    } } : {}),
    setLocked(block, locked) {
      note((forward) => setLocked(blockNow(block), forward ? locked : !locked));
      setLocked(block, locked);
    },
  };
}
