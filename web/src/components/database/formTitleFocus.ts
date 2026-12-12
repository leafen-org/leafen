import { useEffect, type RefObject } from "react";
import { takeFreshForm } from "@/lib/freshDatabases";
import { touchScreen } from "@/lib/screenKind";

/**
 * Where the caret goes as a form's builder is drawn: a form with no title
 * yet — switched to by its tab or from the views' list, opened, or just
 * made from "/" — takes it in its title without moving the page, so the
 * next letter names the form; one with a title leaves the focus where it
 * was. `untitled` is false while a new form asks about its properties, its
 * card keeping the caret. On a touch screen the title waits for a tap
 * rather than raising the keyboard, unless the form was just made there.
 */
export function useFormTitleFocus(title: RefObject<HTMLTextAreaElement | null>, viewId: string, untitled: boolean) {
  useEffect(() => {
    if (!takeFreshForm(viewId) && (!untitled || touchScreen())) return;
    title.current?.focus({ preventScroll: true });
    // The tab pressed to switch, or the list chosen from as it closes, takes
    // the focus back after the view is drawn: the title takes it once more
    // a frame on, unless the person went on into a field or a window.
    const frame = requestAnimationFrame(() => {
      const field = title.current, at = document.activeElement;
      if (!field?.isConnected || at === field) return;
      if (at instanceof HTMLElement && at !== document.body
        && (at.isContentEditable || at.matches("input, textarea, select") || at.closest('[role="dialog"], [role="menu"], [role="listbox"]'))) return;
      field.focus({ preventScroll: true });
    });
    return () => cancelAnimationFrame(frame);
    // Once per form drawn: a title emptied later keeps the caret where it is.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [viewId]);
}
