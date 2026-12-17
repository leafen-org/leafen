/**
 * Whether `root` holds more than `count` elements: the one past the count is
 * looked for, and the browser goes no further. Counting them all went through
 * every element of the page each time — some 7 ms on a page of 30,000 lines
 * at CPU ×2, in the press that opened a side peek beside it.
 */
export function holdsMoreElementsThan(root: Element | Document | null | undefined, count: number): boolean {
  return root ? root.getElementsByTagName("*")[count] !== undefined : false;
}
