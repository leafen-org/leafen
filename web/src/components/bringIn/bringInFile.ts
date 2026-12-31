import { api } from "@/api";
import { fileTransferBounds } from "@/fileTransferWire.generated";
import { sha256Hex } from "@/lib/browserCrypto";
import { newId } from "@/lib/ids";
import { defaultWait, runResponseLossRetry } from "@/lib/storageRetries";
import { nativeWorkspaceFileTransport as transport } from "@/lib/workspaceFileTransport";
import type { Session } from "@/types";

/** Its reader is in no workspace: a file is sent to one, though a link needs none. */
export class NoWorkspaceForFile extends Error {}

/**
 * Sends a shared file here in its parts, the way any large file goes, and
 * answers with the upload's own ID: the import reads the parts themselves, so
 * it never becomes a file of the workspace.
 */
export async function sendShareFile(session: Session, file: File, onPercent: (percent: number) => void, signal: AbortSignal): Promise<string> {
  const workspaceId = (await api.bootstrap(session, null, signal, { pageLimit: 1 })).workspaces[0]?.id;
  if (!workspaceId) throw new NoWorkspaceForFile();
  const retry = { assertCurrentSession: () => undefined, signal, wait: defaultWait };
  onPercent(0);
  const upload = await runResponseLossRetry(() => transport.prepare(session, {
    requestId: newId(), workspaceId, name: file.name, size: file.size, contentType: "application/octet-stream", signal,
  }), retry);
  const bytes = fileTransferBounds.partBytes;
  for (let partNumber = upload.nextPart; partNumber * bytes < file.size; partNumber += 1) {
    const part = file.slice(partNumber * bytes, Math.min(file.size, (partNumber + 1) * bytes));
    const sha256 = await sha256Hex(await part.arrayBuffer());
    await runResponseLossRetry((bytesWent) => transport.uploadPart(session, { part, partNumber, sha256, uploadId: upload.uploadId, signal, bytesWent }), retry);
    onPercent(Math.round((Math.min(file.size, (partNumber + 1) * bytes) / file.size) * 100));
  }
  return upload.uploadId;
}
