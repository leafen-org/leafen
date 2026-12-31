import { openDocumentPreview } from "@/components/apps/DocumentPreview";
import { sandboxedHtmlContentType } from "@/fileSecurityPolicy.generated";
import type { GraphBlock } from "@/contentGraph";
import { embedDocumentKind } from "@/lib/documentKinds";
import { normalizedFileContentType } from "@/lib/fileSecurity";
import type { Session } from "@/types";
import type { useBlockFileActions } from "./useBlockFileActions";

/**
 * Opens an uploaded embed's file in Leafen's preview over the page area, for
 * its "전체화면으로 열기" (an HTML file drawn in its frame with no origin): a Word,
 * Excel, PowerPoint, sheet or HTML file, signed in (the window is the signed-in
 * product's). False where it draws nothing, for the caller's own way.
 */
export function openUploadedEmbedPreview(block: GraphBlock, { session, actions, pageId, workspaceId }: {
  session: Session | null; actions: ReturnType<typeof useBlockFileActions>; pageId: string; workspaceId: string;
}) {
  const fileId = typeof block.content.fileId === "string" ? block.content.fileId : "";
  if (!fileId || !session) return false;
  const name = String(block.content.name ?? ""), type = String(block.content.contentType ?? "");
  const kind = normalizedFileContentType(type) === sandboxedHtmlContentType ? "html" as const : embedDocumentKind(name, type);
  if (!kind) return false;
  openDocumentPreview({ name, kind, resolve: actions.resolve, download: actions.download, pageId, blockId: block.id, workspaceId,
    ...(kind === "html" ? { html: { fileId, blockId: block.id, session } } : {}) });
  return true;
}
