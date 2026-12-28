import { request } from "@/apiTransport";
import { blockMoveOperations, type CopiedStepsInput, type CopiedStepsResponse } from "@/blockMoveWire.generated";
import { serverLacksApi, serverReadsNoField } from "@/lib/earlierServer";
import { sentUntilAnswered } from "@/lib/unansweredRequests";
import { same } from "@/lib/bootstrapSameParts";
import { yTextToRichText } from "@/lib/collaborationCrdtCodec";
import { setBlockRichTexts } from "@/lib/collaborativeText";
import { BLOCK_TEXT_ROOT_PREFIX } from "@/lib/blockTextEditing";
import type { GraphBlock } from "@/contentGraph";
import type { Session } from "@/types";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import type { PastedBlock } from "./markdownPaste";

// A button pasted with a database or a page the server copies for the paste works on the copy, as one copied with its
// page does: its steps name the first by its ID, and left as they were pasted, the new button went on adding its pages
// to the first table. It goes in with the paste's lines, and names the copies once they are made. So do the lines pasted
// in one block with a copy, a toggle's with the database in it: what they mention and link to is the copy's. A line
// beside a database goes on naming the first.

/** What a button's content keeps its steps under. */
export const BUTTON_STEPS = "buttonActionDocument";

/** Every button among pasted blocks, however deep. */
export const pastedButtons = (pasted: readonly PastedBlock[]): PastedBlock[] => pasted.flatMap((block) =>
  block.type === "button" && !!(block.content as Record<string, unknown> | undefined)?.[BUTTON_STEPS] ? [block] : pastedButtons(block.children ?? []));

/** Pasted blocks and all inside them. */
export const pastedWithin = (pasted: readonly PastedBlock[]): PastedBlock[] => pasted.flatMap((block) => [block, ...pastedWithin(block.children ?? [])]);

/** How the page is asked and written: `write` runs a change as the paste's own, `put` sets part of a block's content. */
type NamingPage = { wanted: () => boolean; write: (change: () => void) => void; put: (block: GraphBlock, content: Record<string, unknown>) => void };

/** What blocks hold, named by what the copies `jobIds` made of it: null where the server names none, and once the page
 * was read anew meanwhile, "again" — it is asked again there. */
async function namedByCopies(getAdapter: () => NativeEditorGraphAdapter, session: Session, input: CopiedStepsInput, wanted: () => boolean) {
  const { pageId, signal } = getAdapter(), { path, method } = blockMoveOperations.nameCopiedSteps;
  try {
    return await sentUntilAnswered(() => request<CopiedStepsResponse>(path.replace("{pageId}", encodeURIComponent(pageId)),
      { method, body: JSON.stringify(input), signal }, session), signal);
  } catch (error) {
    // A server of an earlier release names nothing: the blocks stay as they were, as that server's own copies do.
    if (serverLacksApi(error) || serverReadsNoField(error, "bodies")) return null;
    if (!signal.aborted || getAdapter().signal.aborted || !wanted()) throw error;
    return "again" as const;
  }
}

/** Has the page's buttons `ids` name what the copies `jobIds` made: one changed meanwhile keeps its change. */
export async function buttonsNameCopies(getAdapter: () => NativeEditorGraphAdapter, jobIds: readonly string[], ids: readonly string[],
  { wanted, write, put }: NamingPage): Promise<void> {
  const { session } = getAdapter(), now = (id: string) => getAdapter().graph.blocks.find((block) => block.id === id);
  const buttons = ids.map(now).filter((block): block is GraphBlock => block?.type === "button" && !!block.content[BUTTON_STEPS]);
  if (!session || !jobIds.length || !buttons.length) return;
  const named = await namedByCopies(getAdapter, session, { jobIds: [...jobIds], contents: buttons.map((button) => button.content) }, wanted);
  if (named === "again") return buttonsNameCopies(getAdapter, jobIds, ids, { wanted, write, put });
  if (!named || !wanted()) return;
  write(() => buttons.forEach((button, index) => {
    const block = now(button.id), steps = named.contents[index]?.[BUTTON_STEPS];
    // Read again meanwhile, its steps are the same with their fields in another order.
    if (block && steps && same(block.content[BUTTON_STEPS], button.content[BUTTON_STEPS]) && !same(steps, button.content[BUTTON_STEPS])) put(block, { [BUTTON_STEPS]: steps });
  }));
}

// What a block's content names a page, a database or a view by.
const NAMES = /"(?:pageId|childPageId|databaseId|dataSourceId|viewId|link|href|url)":/;

/** Has the page's blocks `ids`, buttons aside, name what the copies `jobIds` made in all they hold: one changed meanwhile keeps its change. */
export async function linesNameCopies(getAdapter: () => NativeEditorGraphAdapter, jobIds: readonly string[], ids: readonly string[],
  { wanted, write, put }: NamingPage): Promise<void> {
  const { session } = getAdapter(), now = (id: string) => getAdapter().graph.blocks.find((block) => block.id === id);
  const words = (id: string) => {
    const document = getAdapter().collaborationDocument;
    return document ? yTextToRichText(document.getText(BLOCK_TEXT_ROOT_PREFIX + id)) ?? [] : [];
  };
  const lines = ids.map(now).filter((block): block is GraphBlock => !!block && block.type !== "button").map((block) => ({ block, spans: words(block.id) }))
    .filter(({ block, spans }) => spans.some((span) => span.mention === "page" || span.mention === "database" || span.link) || NAMES.test(JSON.stringify(block.content)));
  if (!session || !jobIds.length || !lines.length) return;
  const bodies = lines.map(({ block, spans }) => ({ content: block.content, spans: spans as unknown as Record<string, unknown>[] }));
  const named = await namedByCopies(getAdapter, session, { jobIds: [...jobIds], contents: [], bodies }, wanted);
  if (named === "again") return linesNameCopies(getAdapter, jobIds, ids, { wanted, write, put });
  if (!named?.bodies || !wanted()) return;
  const answered = named.bodies;
  write(() => {
    const texts: Parameters<typeof setBlockRichTexts>[1][number][] = [];
    lines.forEach(({ block, spans }, index) => {
      const here = now(block.id), body = answered[index];
      if (!here || !body) return;
      if (same(here.content, block.content) && !same(body.content, block.content)) {
        put(here, Object.fromEntries(Object.entries(body.content).filter(([field, value]) => !same(value, block.content[field]))));
      }
      if (same(words(block.id), spans) && !same(body.spans, spans)) texts.push({ blockId: block.id, spans: body.spans as unknown as typeof spans });
    });
    const document = getAdapter().collaborationDocument;
    if (document) setBlockRichTexts(document, texts);
  });
}
