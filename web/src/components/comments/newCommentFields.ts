/** Where a new comment's field stands: beside a wide page's text, its card there resting too, or in a card or sheet over the page. */
export type NewCommentField = "margin" | "card";

const fields = new Map<string, NewCommentField[]>();
const listeners = new Set<() => void>();
const keyOf = (on: string, blockId: string) => `${on}\u0000${blockId}`;
const say = () => { for (const listener of [...listeners]) listener(); };

/** Says a new comment's field on a block of a page is drawn; gives what takes it back. */
export function holdNewCommentField(on: string, blockId: string, field: NewCommentField) {
  const key = keyOf(on, blockId);
  fields.set(key, [...fields.get(key) ?? [], field]);
  say();
  return () => {
    const left = [...fields.get(key) ?? []];
    left.splice(left.indexOf(field), 1);
    if (left.length) fields.set(key, left);
    else fields.delete(key);
    say();
  };
}

/** Where the field of a new comment on the block stands now, none for null. */
export const newCommentFieldStands = (on: string, blockId: string): NewCommentField | null => fields.get(keyOf(on, blockId))?.at(-1) ?? null;

export function onNewCommentFields(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}
