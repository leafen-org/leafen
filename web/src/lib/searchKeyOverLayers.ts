import type { OverlayKind } from "./overlayKinds";
import { drawnLayers } from "./overlayLayer";

// What is a part of the layer under it, whose way with a key is that layer's: a list beside a menu's row, a card the
// pointer rests by, the toolbar over chosen words.
const PARTS = new Set<OverlayKind | undefined>(["submenu", "inner", "hovercard", "toolbar"]);
const topLayer = () => drawnLayers().find(layer => !PARTS.has(layer.kind()));

/**
 * Whether search opens for its key pressed now ("k" or "p", searchKeyOf), by the windows and menus open (overlayKinds.ts
 * SearchKeys). The one on top says what the key does; one under it that keeps the key keeps it for what is opened from it
 * too, as a list opened in the settings window. One that closes for search is closed here, before search opens.
 */
export function searchKeyOpens(key: string): boolean {
  const ways = drawnLayers().map(layer => layer.searchKeys()), top = topLayer();
  if (ways.includes("none") || ways.includes("p-over") && key !== "p") return false;
  if (top?.searchKeys() === "closes") top.outsidePress();
  return true;
}

/**
 * Whether search's key is heard before the keys of the window or menu on top, which may keep them from the page
 * (keepLayerKeys): not where that holds a page or a text (a peek, a panel, a comment's card), whose chosen words' or
 * picture's ⌘K is their link.
 */
export function searchKeyBeforeLayer(): boolean {
  const top = topLayer();
  return Boolean(top && !top.surface() && top.kind() !== "card" && !top.ref.current?.querySelector("[data-editor-root]"));
}
