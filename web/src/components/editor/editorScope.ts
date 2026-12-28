import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { layerOrigin } from "@/lib/overlayLayer";
import { layersOverPage } from "@/lib/overlayRoot";
import { modalWindows } from "@/lib/modalWindows";

// An editor can hold another editor, as a synced block copy holds the
// editor of its original's content. A keyboard shortcut belongs to the
// editor holding the focus, else to the one last pointed at, else to the
// page's own editor; a click belongs to the innermost editor under it.

let pointedEditorRoot: Element | null = null;

/** The innermost editor an element is in. */
export function editorRootOf(target: EventTarget | null): Element | null {
  return target instanceof Element ? target.closest("[data-editor-root]") : null;
}

export const PEEK = "[data-page-peek],[data-row-peek-panel]";
const MAIN = "#app-main-content";
const CENTER_PEEK = '[data-page-peek][data-mode="center"],[data-row-peek-panel][data-mode="center"]';

/**
 * A center peek open over the page. Peeks are layers over the page
 * (PagePeek, DatabaseRowPage), so only the layers are looked through
 * (layersOverPage): the whole document, a long page's tens of thousands of
 * elements, was gone through at each key a chosen block took (2026-11-14:
 * 12 ms of a ⌘V with a picture chosen at CPU ×2).
 */
function centerPeek(): Element | null {
  return layersOverPage(CENTER_PEEK)[0] ?? null;
}

/** The page's own editor on a peek, or on the page behind any peek: not a synced block's within it. */
function ownEditorOf(surface: Element | null) {
  const editors = [...(surface ?? document).querySelectorAll("[data-editor-root]:not([data-editor-nested])")];
  return (surface ? editors[0] : editors.find((editor) => !editor.closest(PEEK))) ?? null;
}

/**
 * Whether a press or a focus is on the page around an editor — its title,
 * properties and discussion, the bar over it, the room beside it — or a peek
 * around it, and not in it, in another editor or in a menu or window drawn
 * over it: chosen blocks are let go there (a press on the title, on the top
 * bar's empty part or beside the page lets go of a chosen line; the search
 * window opened over it keeps it).
 */
export function besideEditor(target: EventTarget | null, root: Element | null) {
  if (!(target instanceof Element) || !root || editorRootOf(target)) return false;
  if (!root.closest(`${PEEK},${MAIN}`)?.contains(target)) return false;
  const over = target.closest('[role="menu"],[role="dialog"],[role="alertdialog"],[role="listbox"],[role="tooltip"]');
  return !over || over.contains(root);
}

/**
 * Notes the editor a pointer went down in. A blank part of a peek or of the
 * page behind it belongs to that surface's own editor, so ⌘Z there doesn't
 * reach the other's (otherwise it took back text on the page behind).
 */
export function notePointedEditor(target: EventTarget | null) {
  const at = placeOf(target);
  // A press in a menu drawn over everything whose opener isn't known keeps
  // the place it was opened from.
  if (at instanceof Element && !editorRootOf(at) && !at.closest(PEEK) && !at.closest(MAIN)) return;
  pointedEditorRoot = editorRootOf(at) ?? ownEditorOf(at instanceof Element ? at.closest(PEEK) : null);
}

/**
 * Where something is, for whose keys it takes: a press or focus in a menu or
 * window drawn over the page is where that was opened from, a peek's
 * property menu its peek (2026-11-07: renaming a property from a peek's menu
 * went in the page behind's history).
 */
function placeOf(target: EventTarget | null) {
  if (!(target instanceof Element) || editorRootOf(target) || target.closest(PEEK)) return target;
  return layerOrigin(target) ?? target;
}

export function editorCommandOwner() {
  const active = placeOf(document.activeElement);
  const editor = editorRootOf(active);
  if (editor) return editor;
  // Over a center peek the page behind is out of reach; a focus on a peek's own
  // button or panel belongs to its editor.
  const surface = (active instanceof Element ? active.closest(PEEK) : null) ?? centerPeek();
  if (surface) return ownEditorOf(surface);
  return pointedEditorRoot?.isConnected ? pointedEditorRoot : null;
}

/**
 * Whether the keys pressed with the focus nowhere reach the surface an
 * element stands on — a peek, or the page behind any peek: that of the
 * editor holding them (a value box closed in a side peek leaves them its
 * peek's), none holding them any.
 */
export function keysReachSurfaceOf(element: Element | null) {
  const owner = editorCommandOwner();
  return !owner || !element || owner.closest(PEEK) === element.closest(PEEK);
}

/**
 * The page of a peek's editor that a keyboard shortcut would go to now, when
 * one does: what is done in a peek is taken back from it (a property added
 * in a peek goes with ⌘Z there, and not from the page behind once the peek
 * closed).
 */
export function peekPageOwningCommands(): string | null {
  const owner = editorCommandOwner();
  return owner?.closest(PEEK) ? owner.getAttribute("data-editor-page") : null;
}

/**
 * Whether a key presses the control beside the page that holds the focus —
 * the sidebar's, a band's: Return and Space are that control's own, so the
 * blocks chosen on the page don't take them, while their other keys still go
 * to them (a line chosen with Escape, the sidebar's search field pressed and
 * its window closed with Escape: the field ringed and the line still chosen,
 * Return opens search again, ↓ moves the choice to the line under it and
 * Space opens search). A
 * result opened from that field gives it the focus back with its block
 * chosen (searchDismissFocus.ts, useBlockAnchorScroll.ts), so the next Return
 * opens search again.
 */
export function focusedControlPresses(event: KeyboardEvent, root: Element | null) {
  if ((!fieldEnter(event) && event.key !== " ") || event.shiftKey || event.altKey || event.ctrlKey || event.metaKey) return false;
  return focusBesidePage(root, document.activeElement);
}

/** Whether a focus is on a control beside the page (or peek) that holds this editor: the sidebar's, a band's. */
export function focusBesidePage(root: Element | null, active: Element | null) {
  const surface = root?.closest(`${PEEK},${MAIN}`);
  return Boolean(surface && active instanceof HTMLElement && active !== document.body && !surface.contains(active));
}

/**
 * Chosen blocks leave no text range in their editor, nor in the page's title
 * or another text beside it that the focus has left: what is typed or
 * composed then has nowhere to go. A syllable composed after a press between
 * two columns went in the title the caret had been in.
 */
export function dropTextRangeIn(root: Element | null) {
  const shown = window.getSelection(), at = shown?.anchorNode;
  if (!root || !shown || !at) return;
  const text = (at instanceof Element ? at : at.parentElement)?.closest('[contenteditable="true"]');
  if (root.contains(at) || text && !text.contains(document.activeElement) && root.closest(`${PEEK},${MAIN}`)?.contains(text)) shown.removeAllRanges();
}

/**
 * The page whose history a ⌘Z pressed now takes from: that of the editor
 * holding the keys (the page's own, past a synced block's inside it), else
 * the page open behind any peek.
 */
export function pageOwningHistory(): string | null {
  const owner = editorCommandOwner();
  const own = owner ? owner.closest("[data-editor-root]:not([data-editor-nested])") : ownEditorOf(null);
  return own?.getAttribute("data-editor-page") ?? null;
}

/**
 * The pages' own editors in view a ⌘Z may take from, with no text field
 * holding the focus: every page open here, peeks beside it among them, or a
 * center peek's alone over the page. None while the keys are a synced
 * block's, which keeps its own.
 */
export function editorsUndoing(): Element[] {
  const owner = editorCommandOwner();
  if (owner?.hasAttribute("data-editor-nested")) return [];
  const over = centerPeek();
  return [...(over ?? document).querySelectorAll("[data-editor-root]:not([data-editor-nested])")];
}

/** Whether a keyboard shortcut belongs to the editor with this root. */
export function editorOwnsKeyboard(root: Element | null, nested: boolean) {
  const owner = editorCommandOwner();
  return owner ? owner === root : !nested;
}

/**
 * Whether a window is open over the editor with this root, one that doesn't
 * hold it: the window has the keys, its focus in it or not. The picture view
 * keeps the focus off itself, and the blocks chosen under it took its keys —
 * its Escape let them go and left the view, its arrows moved the choice
 * (2026-11-29); that Escape closes the view.
 */
export function windowOpenOver(root: Element | null) {
  return modalWindows().some(window => !root || !window.contains(root));
}
