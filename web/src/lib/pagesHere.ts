import * as Y from "yjs";
import { pageBlocksCopyText } from "@/components/editor/blockClipboard";
import { withKeptWrites, type KeptGraphWrites } from "@/components/product/snapshotKeptWrites";
import type { GraphBlock } from "@/contentGraph";
import type { Session } from "@/types";
import { BLOCK_TEXT_ROOT_PREFIX } from "./blockTextEditing";
import { yTextToRichText } from "./collaborationCrdtCodec";
import { localFirstProductCache } from "./localFirstProductCache";
import { knownPageName } from "./pageNames";
import { serverIdentity } from "./serverOrigin";
import { shownGraph } from "./shownGraphs";
import type { TextSpan } from "./types";
import { listYgoRecoveryLocalEdits } from "./ygoRecoveryLog";

// Pages as this device's copies hold them, without the server: which ones, by
// name, and all their words to keep elsewhere. A person whose server was put
// back to a backup is told so what of theirs it lacks, before the copies go
// (ServerRestoredDialog.tsx).

/** A page by its name as this device last knew it, "" for one with none. */
export type PageHere = { pageId: string; workspaceId: string; title: string };

/** The names of pages, from the lists and pages this device keeps. */
export async function namePagesHere(session: Session, pageIds: readonly string[]): Promise<PageHere[]> {
  if (!pageIds.length) return [];
  const kept = { principalId: session.user.id, serverKey: serverIdentity() };
  const list = await localFirstProductCache.bootstrap.readCache({ key: "default", ...kept }).catch(() => null);
  const listed = new Map(list?.value.pages.map((page) => [page.id, page]));
  return Promise.all(pageIds.map(async (pageId) => {
    const page = listed.get(pageId), row = page ? null : (await localFirstProductCache.rowPage.read({ key: pageId, ...kept }).catch(() => null))?.page;
    const title = page?.title ?? Object.values(row?.row.values ?? {}).find(({ type }) => type === "title")?.value;
    return { pageId, workspaceId: page?.workspaceId ?? row?.workspaceId ?? "", title: (knownPageName(pageId)?.title || (typeof title === "string" ? title : "")).trim() };
  }));
}

/** A page's words as "페이지 내용 복사하기" gives them, from its copy here with its changes kept for the server on it. */
async function wordsHere(session: Session, { pageId, workspaceId }: PageHere, writes: KeptGraphWrites, names: ReadonlyMap<string, string>): Promise<string> {
  const userId = session.user.id;
  const [copy, [text]] = await Promise.all([
    shownGraph(userId, pageId)
      ?? localFirstProductCache.graph.readCache({ key: pageId, principalId: userId, serverKey: serverIdentity() }).then((kept) => kept?.value ?? null),
    listYgoRecoveryLocalEdits(userId, { pageId }),
  ]);
  const document = new Y.Doc();
  try {
    for (const update of text?.updates ?? []) Y.applyUpdate(document, update);
    const spans = (block: GraphBlock) => yTextToRichText(document.getText(BLOCK_TEXT_ROOT_PREFIX + block.id))
      ?? (Array.isArray(block.content.rich) ? block.content.rich as TextSpan[] : []);
    if (copy) {
      return pageBlocksCopyText({ graph: withKeptWrites(copy, writes).graph, pageId, workspaceId, spans, pageTitle: (id) => knownPageName(id)?.title.trim() || names.get(id) });
    }
    // Its blocks aren't kept here, only their words.
    return [...document.share.keys()].filter((name) => name.startsWith(BLOCK_TEXT_ROOT_PREFIX))
      .map((name) => document.getText(name).toString()).filter((line) => line.trim()).join("\n");
  } finally {
    document.destroy();
  }
}

/** Pages' words, each under its name, one after another. */
export async function pagesHereText(
  session: Session, pages: readonly PageHere[], untitled: string, keptWrites: (pageId: string) => Promise<KeptGraphWrites>,
): Promise<string> {
  const names = new Map(pages.map(({ pageId, title }) => [pageId, title]));
  const parts: string[] = [];
  for (const page of pages) {
    const words = await wordsHere(session, page, await keptWrites(page.pageId), names);
    parts.push(`# ${page.title || untitled}\n\n${words.trim()}`.trim());
  }
  return `${parts.join("\n\n\n")}\n`;
}
