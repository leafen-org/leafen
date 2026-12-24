// A canvas's table under a screen read from the right, its first column at the
// right. prosemirror-tables takes every table's columns to go from left to
// right, so its plugins are told the mirror of what the hand does there: where
// the pointer is on a cell, how far a column's edge is drawn, and which way an
// arrow goes from cell to cell.
import { readsFromRight } from "@leafen/shared-web/readingSides";
import type { Plugin } from "@tiptap/pm/state";
import { CellSelection, columnResizing, columnResizingPluginKey, tableEditing } from "@tiptap/pm/tables";
import type { EditorView } from "@tiptap/pm/view";

const MIRROR: Record<string, string> = { ArrowLeft: "ArrowRight", ArrowRight: "ArrowLeft" };

/** Cells chosen by ⇧ and an arrow, or gone on from as chosen: the way the arrow points on the screen. */
export function tableCells(): Plugin {
  const plugin = tableEditing();
  const heard = plugin.props.handleKeyDown;
  if (!readsFromRight() || !heard) return plugin;
  plugin.props.handleKeyDown = (view: EditorView, event: KeyboardEvent) => {
    const key = event.shiftKey || view.state.selection instanceof CellSelection ? MIRROR[event.key] : undefined;
    const { shiftKey, altKey, ctrlKey, metaKey } = event;
    return heard.call(plugin, view, key ? new KeyboardEvent("keydown", { key, shiftKey, altKey, ctrlKey, metaKey }) : event);
  };
  return plugin;
}

/** Columns made wider and narrower by the edge each ends at: here the left one, drawn out to the left. */
export function tableResizing(): Plugin {
  const plugin = columnResizing({ handleWidth: 5, cellMinWidth: 60 });
  const heard = plugin.props.handleDOMEvents;
  if (!readsFromRight() || !heard) return plugin;
  const { mousemove, mousedown } = heard;
  plugin.props.handleDOMEvents = {
    ...heard,
    mousemove: (view: EditorView, event: MouseEvent) => {
      const cell = event.target instanceof Element ? event.target.closest("td, th")?.getBoundingClientRect() : null;
      const { target, clientX, clientY } = event;
      return mousemove?.call(plugin, view, { target, clientY, clientX: cell ? cell.left + cell.right - clientX : clientX } as MouseEvent);
    },
    mousedown: (view: EditorView, event: MouseEvent) => {
      const taken = mousedown?.call(plugin, view, event);
      const drag = columnResizingPluginKey.getState(view.state)?.dragging;
      if (!drag) return taken;
      const from = event.clientX;
      let at = from;
      // Heard before the plugin hears it, which takes how far the pointer is past where the drag began.
      const follow = (next: MouseEvent) => {
        at = next.clientX;
        if (next.type === "mouseup") for (const heard of ["mousemove", "mouseup"] as const) window.removeEventListener(heard, follow, true);
      };
      for (const heard of ["mousemove", "mouseup"] as const) window.addEventListener(heard, follow, true);
      const mirrored = { startWidth: drag.startWidth, get startX() { return 2 * at - from; } };
      view.dispatch(view.state.tr.setMeta(columnResizingPluginKey, { setDragging: mirrored }));
      return taken;
    },
  };
  return plugin;
}
