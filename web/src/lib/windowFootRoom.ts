/** Where a toast at the window's foot stands: its sides, its height, and how far off the foot. */
export interface ToastPlace { left: number; right: number; height: number; bottom: number }

/** How far over the buttons a toast stands. */
const GAP = 8;
/** A window's last buttons this near its bottom edge are its foot. */
const AT_FOOT = 40;

/**
 * The distance from the screen's foot a toast stands at to stay over the
 * buttons at an open window's foot, null where it doesn't meet them. A
 * window's buttons stand at its right end, clear of the toast at the bottom's
 * middle; a small one on a short screen reaches down there with its "취소"
 * and "저장" in the middle, half under what the toast says of the press.
 */
export function windowFootRoom(over: HTMLElement | null, toast: ToastPlace): number | null {
  if (!over || typeof window === "undefined") return null;
  const last = [...over.querySelectorAll<HTMLElement>("button")].filter((button) => button.getClientRects().length > 0).at(-1);
  if (!last) return null;
  const edge = over.getBoundingClientRect().bottom, row = last.getBoundingClientRect();
  if (row.bottom > edge || row.bottom < edge - AT_FOOT) return null;
  const foot = window.innerHeight - toast.bottom;
  if (row.bottom <= foot - toast.height || row.top >= foot) return null;
  const beside = [...last.parentElement?.children ?? []].map((part) => part.getBoundingClientRect())
    .filter((part) => part.width > 0 && part.bottom > row.top && part.top < row.bottom);
  if (beside.every((part) => part.right <= toast.left || part.left >= toast.right)) return null;
  return Math.max(0, Math.ceil(window.innerHeight - row.top + GAP));
}
