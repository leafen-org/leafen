import { fileTransferBounds, fileTransferErrorCodes } from "@/fileTransferWire.generated";
import { loadSession } from "@/lib/authSessionStore";
import { errorField } from "@/lib/errorField";
import { newId } from "@/lib/ids";
import { afterPageMade } from "@/lib/pagesNotYetMade";
import { uploadWorkspaceFile } from "@/lib/storage";
import type { BlockUploadJob } from "./blockUploadJobs";
import { blockUploadErrorMessage, blockUploadScope, type DroppedFileBlockType } from "./fileDrop";

// How a file put in a block goes to the server and what its refusal says, the
// same for one just put in and one taken up again from this device.

// What the server answers of an upload it let go of.
const LET_GO_CODES: ReadonlySet<unknown> = new Set([fileTransferErrorCodes.uploadExpired, fileTransferErrorCodes.requestIdReused, fileTransferErrorCodes.uploadUnavailable]);

/** What a job of a file for a block of this kind does: `send` and `failed` of a BlockUploadJob. */
export function fileSending(kind: string, blockId: string, name: string, size: number): Pick<BlockUploadJob, "send" | "failed"> {
  const scope = blockUploadScope(kind === "embed" ? "file" : kind as DroppedFileBlockType);
  return {
    async send(running, onProgress) {
      const { signal } = running.controller, userId = running.session?.user.id;
      const file = running.file ?? await running.read?.();
      if (!file) throw new Error("The file isn't on this device any more.");
      // A page made here goes first: no file goes up for a page the server doesn't have.
      await afterPageMade(running.pageId, signal);
      // One request however often it is sent, by this tab or the next: the server takes the file once.
      let requestId = running.id;
      for (let anew = false; ;) {
        const token = loadSession()?.token;
        try {
          return await uploadWorkspaceFile(file, scope, { workspaceId: running.workspaceId, pageId: running.pageId, blockId }, { signal, onProgress, requestId, toldOfByCaller: true });
        } catch (error) {
          const now = loadSession();
          if (signal.aborted) throw error;
          // The sign-in was renewed while it waited: it goes on under the new one.
          if (userId && now?.user.id === userId && now.token !== token) continue;
          const code = errorField(error, "code");
          // Begun so long ago that the server let go of it, or of the file it was up as with no block to be in: begun again.
          if (anew || !LET_GO_CODES.has(code)) throw error;
          anew = true;
          requestId = newId();
        }
      }
    },
    failed(failure) {
      const identity = size > fileTransferBounds.maxFileBytes ? "too_large" : "unknown";
      return { error: blockUploadErrorMessage(failure, name, identity), retryable: identity === "unknown" };
    },
  };
}
