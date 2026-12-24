import type { HTMLAttributes, ReactNode } from "react";
import type { KeyboardShortcutId } from "@/lib/keyboardShortcuts";
import { arrangeMenu, type MenuLine } from "@/lib/menuOrder";
import styles from "./editorStyles.generated.module.css";

/** A line of the block menu, or a thing its search finds under a list's name ("turn:quote", "text:red"). */
export type BlockMenuRowName = MenuLine | `${string}:${string}` | "back" | "confirm-inline";

/** One of the menu's own rows as its search finds it: by its name and its English one. */
export type BlockMenuFoundRow = {
  id: MenuLine; title: string; en: string; run(): void; hint?: string;
  /** The keys beside it, which run it while the menu is open. */
  shortcut?: KeyboardShortcutId;
  attributes?: HTMLAttributes<HTMLButtonElement> & Record<string, unknown>;
  content?: (labelProps: HTMLAttributes<HTMLElement>) => ReactNode;
};

/**
 * The block menu's rows as it shows them, in the menus' order (menuOrder's
 * "block") whichever block they are of — a line of text's, a picture's, a
 * file's, a table's, a database's, several blocks' or a reader's —, a line
 * between its parts and `head`, the block's kind, over the first.
 */
export function blockMenuInOrder<Action extends { id: BlockMenuRowName; before?: ReactNode }>(actions: Action[], head: ReactNode): Action[] {
  const divider = <div className={styles.menuDivider} role="separator" />;
  return arrangeMenu("block", actions, (action) => action.id as MenuLine).flatMap(({ rows }, part) => rows.map((action, index) => {
    action.before = index > 0 ? undefined : part > 0 ? divider : head;
    return action;
  }));
}
