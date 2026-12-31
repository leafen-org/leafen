import type { GraphOperation } from "@/contentGraph";
import { graphWireErrorCodes } from "@/contentGraphWire.generated";
import { errorField } from "@/lib/errorField";
import type { NativeGraphLaneEvent, NativeGraphMutation } from "./nativePageLaneEntries";

type SendsGraph = (input: NativeGraphMutation, signal?: AbortSignal) => Promise<unknown>;
/**
 * Sends a block change the server refused for what it names made again
 * (blockChangeRemade.ts); throws `refusal` when it can't be, and tells
 * `leftOut` what of it the server still refused when the rest was taken.
 */
export type RemakesGraph = (input: NativeGraphMutation, refusal: unknown, signal: AbortSignal | undefined,
  leftOut: (operations: unknown[]) => void) => Promise<unknown>;

/** Whether the server refused a graph change for naming what its page doesn't hold. */
export const refusedForWhatItNames = (error: unknown) => errorField(error, "code") === graphWireErrorCodes.referenceInvalid;

/** Whether the server refused a graph change for a block's content, a database's name or description, or a property's settings, someone else changed since they were read here. */
export const refusedForChangedContent = (error: unknown, operations: readonly unknown[]) => errorField(error, "code") === graphWireErrorCodes.revisionConflict
  && (operations as readonly GraphOperation[]).some((operation) => operation.kind === "upsertBlock" && operation.block.baseContent !== undefined
    || operation.kind === "upsertDataSource" && operation.dataSource.base !== undefined
    || operation.kind === "upsertProperty" && operation.property.base?.joinsWords === true);

/**
 * A graph change's sending with its making again in it: refused for naming
 * what the page doesn't hold, or for a block's content changed elsewhere
 * since, it is refused for good only once it can't be
 * made again, and one made again that meets a server busy or out of reach
 * fails as that sending, so that it waits, kept, as any change does.
 * What of it was left out is told as a change of that refused (`tell`), so the
 * person hears it and the page is read again. `goesBehind`, asked as it is
 * refused, leaves it refused as it is, to go again behind the page's other
 * changes (graphChangesBehind.ts).
 */
export function madeAgainWhenRefused(send: SendsGraph, remake: RemakesGraph | undefined, tell: (event: NativeGraphLaneEvent) => void,
  goesBehind?: () => boolean | Promise<boolean>): SendsGraph {
  return (input, signal) => send(input, signal).catch(async (error: unknown) => {
    if (!remake || !refusedForChangedContent(error, input.operations) && (!refusedForWhatItNames(error) || await goesBehind?.())) throw error;
    return remake(input, error, signal, (operations) => tell({ error, kind: "rejected", pageId: input.pageId, written: { ...input, operations } }));
  });
}
