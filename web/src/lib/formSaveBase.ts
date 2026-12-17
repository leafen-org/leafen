import type { FormConfigureBase } from "@/formWire.generated";

// A form's saving carries the form its changes were made on (its `base`), and
// the server writes what differs between the two over the form as it is by
// then (form_save_merge.go), so what another changed meanwhile stays.

const sameValue = (left: unknown, right: unknown) => JSON.stringify(left) === JSON.stringify(right);
const isRecord = (value: unknown): value is Record<string, unknown> => Boolean(value) && typeof value === "object" && !Array.isArray(value);
type Item = { id: string };
const areItems = (value: unknown): value is Item[] => Array.isArray(value) && value.every((item) => isRecord(item) && typeof item.id === "string");
const idsOf = (items: readonly Item[]) => items.map(({ id }) => id);
const itemOf = (items: readonly Item[], id: string) => items.find((item) => item.id === id);

function partBefore(read: unknown, sent: unknown, next: unknown): unknown {
  if (sameValue(sent, next)) return read;
  if (isRecord(read) && isRecord(sent) && isRecord(next)) {
    const keys = new Set([...Object.keys(read), ...Object.keys(sent), ...Object.keys(next)]);
    return Object.fromEntries([...keys].map((key) => [key, partBefore(read[key], sent[key], next[key])]).filter(([, value]) => value !== undefined));
  }
  // Questions and their condition groups, each by its ID: one added since
  // `read` stays added, and their order is a part of its own.
  if (areItems(read) && areItems(sent) && areItems(next)) {
    const order = sameValue(idsOf(sent), idsOf(next)) ? read : sent;
    return [...new Set([...idsOf(order), ...idsOf(read)])].flatMap((id) => {
      const before = itemOf(read, id);
      const item = before && partBefore(before, itemOf(sent, id), itemOf(next, id));
      return item ? [item] : [];
    });
  }
  return sent;
}

/**
 * The base of a form's saving, `next`, sent while the one before it, `sent`,
 * made on `read`, has no answer yet: what either of the two changed differs
 * from `next` in it. So the later carries the changes of both, should the
 * server refuse the earlier, and what it put back as `read` has it is put
 * back, should the server have taken the earlier.
 */
export function formSaveBase<Saved extends FormConfigureBase>(read: Saved, sent: Saved, next: Saved): Saved {
  return partBefore(read, sent, next) as Saved;
}
