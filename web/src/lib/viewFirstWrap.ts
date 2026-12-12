/**
 * Whether a new view of a layout wraps all its content at first: a table
 * and a board (a table made by "/표 보기" and an untouched new inline
 * database too), so long values read whole. Views already made keep what they have.
 */
export function viewWrapsAtFirst(type: string) {
  return type === "table" || type === "board";
}
