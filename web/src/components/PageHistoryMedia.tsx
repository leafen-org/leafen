import { useMemo, useRef } from "react";
import { emptyContentGraph, type GraphBlock } from "@/contentGraph";
import { loadSession } from "@/lib/authSessionStore";
import type { PageHistoryBlock } from "@/pageHistoryWire.generated";
import type { Session } from "@/types";
import { ImageBlock, MediaBlock } from "./editor/MediaBlockContent";
import { PdfBlock } from "./editor/PdfBlock";
import { safeMediaUrl } from "./editor/mediaBlockUrl";
import type { EditorDatabaseAdapters, NativeEditorGraphAdapter } from "./editor/editorRuntimeTypes";
import { PageHistoryMediaMenu } from "./PageHistoryMediaMenu";

// A version's image, PDF, video or audio block shows as the page shows it,
// as Notion's preview draws them (seen 2026-10-18: a PDF as its viewer, an
// image as its picture); a file block stays its row.
const HISTORY_MEDIA_TYPES = new Set(["image", "pdf", "video", "audio"]);

/** Whether a version's block is media with something to show. */
export function historyMediaShown(block: PageHistoryBlock) {
  if (!HISTORY_MEDIA_TYPES.has(block.type)) return false;
  const fileId = typeof block.content.fileId === "string" ? block.content.fileId : "";
  return Boolean(fileId || safeMediaUrl(block.content.url));
}

// A version is never cut short: nothing it draws waits on the page's own life.
const STILL = new AbortController().signal;
const NO_DATABASES: EditorDatabaseAdapters = { pendingToolbarDataSourceIds: new Set(), canComment: false };

/**
 * A version as a reader who may not comment sees the page: its own blocks,
 * the page and workspace its files and links belong to, and nothing to change
 * or comment on. The media read all of these; an edit they could ask is never
 * offered to a reader.
 */
function versionReader(session: Session | null, pageId: string, workspaceId: string, blocks: readonly PageHistoryBlock[]) {
  return {
    pageId, workspaceId, session, readOnly: true, generation: 0, signal: STILL,
    graph: { ...emptyContentGraph, blocks: blocks as unknown as GraphBlock[] },
    database: NO_DATABASES, collaborationDocument: null, mentionSnapshot: null, pagePlaceholderBlockId: null,
    isCurrent: () => false,
  } as unknown as NativeEditorGraphAdapter;
}

/**
 * The page's own block, read-only, as Notion's preview draws a version's
 * media (seen 2026-12-08 in Chrome at 1440: a picture with its "⋯" alone, a
 * video with its original and "⋯", a PDF with full screen, download and "⋯",
 * no comment; a press on a picture shows it full screen) — a reader's who may
 * not comment. Its tools are heard within its own box (PageHistoryMediaMenu),
 * an editor root of its own nested in no page, so the page's editor under the
 * history never takes them for its block of the same id.
 */
export function PageHistoryMedia({ block, blocks, pageId, workspaceId }: {
  block: PageHistoryBlock;
  /** The version's blocks, which a picture's full screen steps through. */
  blocks: readonly PageHistoryBlock[];
  pageId: string;
  workspaceId: string;
}) {
  const session = loadSession();
  // The session read again each draw is the same until its token changes.
  const adapter = useMemo(() => versionReader(session, pageId, workspaceId, blocks), [session?.token, pageId, workspaceId, blocks]);
  const scope = useRef<HTMLDivElement>(null);
  const graphBlock = block as unknown as GraphBlock;
  return (
    <div ref={scope} data-editor-root={`history-media:${block.id}`} data-editor-nested="true">
      {block.type === "image" ? <ImageBlock adapter={adapter} block={graphBlock} />
        : block.type === "pdf" ? <PdfBlock adapter={adapter} block={graphBlock} />
        : <MediaBlock adapter={adapter} block={graphBlock} />}
      <PageHistoryMediaMenu adapter={adapter} block={graphBlock} scope={scope} />
    </div>
  );
}
