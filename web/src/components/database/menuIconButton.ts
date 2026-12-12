/**
 * The name and state of a button drawn as an icon alone in a menu or a
 * settings panel that opens a picker or a menu of its own, one rule for
 * every such button: its name is read out alone, with no title and so no
 * dark tip. Only the ⓘ beside a name, which opens its description's line,
 * names itself in a tip (DescribeButton).
 */
export function menuIconButtonProps(name: string, open: boolean) {
  return { "aria-label": name, "aria-haspopup": "dialog", "aria-expanded": open } as const;
}
