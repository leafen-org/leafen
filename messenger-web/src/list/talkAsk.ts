// The list item whose thread is to open as the list opens it: a comment on
// it was followed from the activity. Apart from the list's screens, which
// come as a list is first opened.
let asked = "";

/** Has the item's thread open as the list opens it. */
export const askTalk = (item: string) => void (asked = item);

/** Whether the item's thread was asked to open, once. */
export const takeTalk = (item: string) => {
  const was = asked === item;
  if (was) asked = "";
  return was;
};
