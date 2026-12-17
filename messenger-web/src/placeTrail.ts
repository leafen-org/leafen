// Where the reader has been: the conversation they were in before the one
// open now, which an agent opened next is told of (app_context_changed).
let now = "";
let before = "";

/** The reader came to a conversation. */
export function cameTo(id: string) {
  if (id && id !== now) [before, now] = [now, id];
}

/** The conversation they were in before this one. */
export function cameFrom(): string {
  return before;
}
