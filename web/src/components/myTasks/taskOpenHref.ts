import { pageHref } from "@/lib/navigation";
import { touchScreen } from "@/lib/screenKind";

/**
 * Where a task of "내 작업" opens — pressed on its page, in the home's
 * widget, or made by "새 작업": in the peek over the place listing it
 * (`peek`), its database named in the peek's bar to move it to another; on a
 * touch screen, a phone's or a tablet's, as its own page, back going back to
 * the list, as a database view's rows open there (useDatabaseViewController)
 * — a peek's bar of small pointer tools is no way to close a page by touch.
 */
export function taskOpenHref(rowId: string, peek: (rowId: string) => string) {
  return taskOpensAsPage() ? pageHref(rowId) : peek(rowId);
}

/** Whether a task of "내 작업" opens as its own page here (taskOpenHref). */
function taskOpensAsPage() {
  return touchScreen();
}
