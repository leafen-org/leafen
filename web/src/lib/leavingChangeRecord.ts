import type { LocalSecretBox } from "./localSecretBox";
import { openWrittenDown, sealWrittenDown } from "./writtenDownSeal";

export { prepareWrittenDownSeal as readyLeavingSeal } from "./writtenDownSeal";

// A change written down as the page goes, sealed under the passphrase lock. A
// sealed box's bytes are put as text to lie in localStorage; its mutation says
// nothing of what was written and tells which one was answered. Under the
// device's own key it is sealed too, at once (`device`, writtenDownSeal.ts), as
// the store it goes into is: until 2026-12-10 it lay there as it was. Its page
// is named beside it then, as the store's lane names it.

export type SealedLeavingChange = { kind: "sealed"; mutationId: string } & ({ envelope: string } | { device: string; pageId: string });

// A step at a time: a large change (a pasted table) spread whole into one
// call overran the call stack, and the change couldn't be written down.
function bytesToText(bytes: Uint8Array) {
  let binary = "";
  for (let at = 0; at < bytes.length; at += 0x8000) binary += String.fromCharCode(...bytes.subarray(at, at + 0x8000));
  return btoa(binary);
}

function textToBytes(text: string): Uint8Array<ArrayBuffer> {
  const binary = atob(text);
  const bytes = new Uint8Array(binary.length);
  for (let index = 0; index < binary.length; index += 1) bytes[index] = binary.charCodeAt(index);
  return bytes;
}

export async function sealLeavingChange(
  box: LocalSecretBox,
  context: string,
  mutationId: string,
  change: unknown,
): Promise<SealedLeavingChange> {
  const sealed = await box.seal(change, context);
  return {
    envelope: JSON.stringify(sealed, (_, value: unknown) => (
      value instanceof Uint8Array ? { bytes: bytesToText(value) } : value
    )),
    kind: "sealed",
    mutationId,
  };
}

const encoder = new TextEncoder();
const sealedTo = (context: string, mutationId: string) => JSON.stringify([context, mutationId]);

/**
 * A change, as it is to be written down now under the device's own key: sealed, with what is written beside it (its
 * tab, when it was made) as it is; itself where the device's encryption is off; null while the tab has no key yet.
 */
export function sealLeavingForDevice<Record extends { kind: "graph" | "metadata" | "creation"; input: { mutationId: string; pageId: string } }>(
  userId: string,
  context: string,
  record: Record & { tab?: string; made?: number },
): Record | (SealedLeavingChange & { tab?: string; made?: number }) | null {
  const { tab, made, ...change } = record;
  const { mutationId, pageId } = change.input;
  const device = sealWrittenDown(userId, sealedTo(context, mutationId), encoder.encode(JSON.stringify(change)));
  if (device === "clear") return record;
  return device === null ? null : { kind: "sealed", mutationId, pageId, device, ...(tab ? { tab } : {}), ...(made ? { made } : {}) };
}

export async function openLeavingChange<Change>(
  box: LocalSecretBox | null,
  context: string,
  record: SealedLeavingChange,
  userId: string,
): Promise<Change | undefined> {
  if ("device" in record) {
    const bytes = await openWrittenDown(userId, sealedTo(context, record.mutationId), record.device);
    return bytes ? JSON.parse(new TextDecoder().decode(bytes)) as Change : undefined;
  }
  if (!box) return undefined;
  const stored: unknown = JSON.parse(record.envelope, (_, value: unknown) => {
    const bytes = value && typeof value === "object" ? Reflect.get(value, "bytes") : undefined;
    return typeof bytes === "string" ? textToBytes(bytes) : value;
  });
  return box.open<Change>(stored, context);
}

export function leavingMutationId(record: { mutationId: string } | { input: { mutationId: string } }): string {
  return "input" in record ? record.input.mutationId : record.mutationId;
}
