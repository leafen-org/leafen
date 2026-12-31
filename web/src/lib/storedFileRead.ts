import { LeafenTransportError } from "@/apiTransport";
import { createDiagnosticReference } from "./diagnosticTrace";
import { resolveWorkspaceFileUrl } from "./fileUrls";
import type { PublicFileUrl } from "./publicFileUrls";

/**
 * Reads a stored file at the address it has now, for a place that takes its
 * bytes: a published page's from its public route, else the server's, or the
 * copy this device keeps where the server can't be reached. With neither it
 * fails as a request the server gave no answer to (fileWaitsForServer).
 */
export async function readStoredFileAt<Value>(
  fileId: string,
  publicFileUrl: PublicFileUrl | null,
  read: (address: string) => Promise<Value>,
): Promise<Value> {
  if (publicFileUrl) return read(publicFileUrl(fileId));
  const address = await resolveWorkspaceFileUrl(fileId);
  if (!address) throw new LeafenTransportError(createDiagnosticReference(), new Error("The file waits for the server."));
  try {
    return await read(address);
  } finally {
    if (address.startsWith("blob:")) URL.revokeObjectURL(address);
  }
}
