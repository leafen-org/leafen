import { databaseRowPageErrorCodes } from "@/databaseRowPageWire.generated";
import type { Session } from "@/types";
import { errorField } from "./errorField";
import { sendKeptPageMetadata, type NativePageMetadataChange } from "./nativePageMetadata";
import type { ChangeMade, PageStateMade } from "./pageStateMade";

/**
 * Sends a kept change of a database item's lock, archive or trash by its
 * row's route (`send`), or, the item's page gone out of its database since —
 * moved out elsewhere, a page of its own —, as that page's, under the same
 * ID: what was done to the same thing since then is judged alike
 * (pageStateMade.ts). Refused by the row's route as not there, a lock pressed
 * offline on an item someone then moved out was dropped, the two changes
 * having nothing to do with each other. One with no page of its own there
 * either is refused as the row's route refused it.
 */
export async function sendToRowOrPageNow<Result>(session: Session, rowId: string, change: Pick<NativePageMetadataChange, "isLocked" | "isArchived" | "inTrash">,
  { after, at, mutationId }: Partial<ChangeMade> & { mutationId: string }, send: () => Promise<Result>, signal?: AbortSignal): Promise<Result | Awaited<ReturnType<typeof sendKeptPageMetadata>>> {
  try {
    return await send();
  } catch (error) {
    if (at === undefined || errorField(error, "code") !== databaseRowPageErrorCodes.notFound) throw error;
    const made: PageStateMade = Object.fromEntries(Object.keys(change).map((part) => [part, at]));
    return sendKeptPageMetadata(session, { baseline: { cursor: 0, inTrash: false, parentId: "", title: "" }, change, made, mutationId, pageId: rowId, ...(after ? { after } : {}) }, signal)
      .catch((refused: unknown) => { throw errorField(refused, "status") === 404 ? error : refused; });
  }
}
