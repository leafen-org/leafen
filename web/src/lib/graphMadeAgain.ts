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

/**
 * A graph change's sending with its making again in it: refused for naming
 * what the page doesn't hold, it is refused for good only once it can't be
 * made again, and one made again that meets a server busy or out of reach
 * fails as that sending, so that it waits, kept, as any change does.
 * What of it was left out is told as a change of that refused (`tell`), so the
 * person hears it and the page is read again. `goesBehind`, asked as it is
 * refused, leaves it refused as it is, to go again behind the page's other
 * changes (graphChangesBehind.ts).
 */
export function madeAgainWhenRefused(send: SendsGraph, remake: RemakesGraph | undefined, tell: (event: NativeGraphLaneEvent) => void,
  goesBehind?: () => boolean): SendsGraph {
  return (input, signal) => send(input, signal).catch((error: unknown) => {
    if (!refusedForWhatItNames(error) || goesBehind?.() || !remake) throw error;
    return remake(input, error, signal, (operations) => tell({ error, kind: "rejected", pageId: input.pageId, written: { ...input, operations } }));
  });
}
