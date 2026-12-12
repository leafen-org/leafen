/**
 * How a click on a row or card opens it: ⌘ or Ctrl in a new tab, ⌥ in
 * the side peek, otherwise as the view opens its pages.
 */
export function rowOpenModeOfClick(event: { metaKey: boolean; ctrlKey: boolean; altKey: boolean }): "default" | "new_tab" | "side" {
  return event.metaKey || event.ctrlKey ? "new_tab" : event.altKey ? "side" : "default";
}
