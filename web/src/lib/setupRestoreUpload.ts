// A backup file sent to a server not set up yet (server: setup_restore_upload.go):
// in parts, going on from what came where the connection breaks off, and from
// there again when the same file is chosen another time.

import { api } from "@/api";
import { LeafenApiError } from "@/apiTransport";
import type { SetupRestoreUploaded } from "@/lib/setupRestore";

/** How long it goes on trying with nothing coming through. */
const GIVEN_UP_AFTER_MS = 3 * 60_000;
const LONGEST_WAIT_MS = 10_000;

/** A refusal says why at once; a connection cut, a server starting again or a part still being taken is tried again. */
function passing(cause: unknown): boolean {
  return !(cause instanceof LeafenApiError) || cause.status === 0 || cause.status === 409 || cause.status === 429
    || (cause.status >= 500 && cause.status !== 507) || cause.status === 408;
}

export async function sendSetupRestoreFile(file: File, setupCode: string, sent: (bytes: number) => void, signal: AbortSignal): Promise<SetupRestoreUploaded> {
  let answer: SetupRestoreUploaded | null = null;
  let since = Date.now();
  let wait = 500;
  for (;;) {
    try {
      answer ??= await api.setupRestoreUpload({ setupCode, name: file.name, bytes: file.size, modified: file.lastModified }, signal);
      sent(answer.received);
      if (answer.whole) return answer;
      const at = answer.received;
      answer = await api.setupRestoreUploadPart(answer.id, at, file.slice(at, at + answer.part), setupCode, signal);
      if (answer.received > at) { since = Date.now(); wait = 500; }
    } catch (cause) {
      signal.throwIfAborted();
      // Kept no longer, as after a day: it begins again.
      const gone = cause instanceof LeafenApiError && cause.status === 404 && answer !== null;
      if ((!passing(cause) && !gone) || Date.now() - since > GIVEN_UP_AFTER_MS) throw cause;
      answer = null;
      await new Promise((resolve) => { window.setTimeout(resolve, wait); });
      wait = Math.min(wait * 2, LONGEST_WAIT_MS);
    }
  }
}
