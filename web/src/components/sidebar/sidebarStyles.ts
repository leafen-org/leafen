import chromeStyles from "./SidebarChrome.module.css";
import layoutStyles from "./SidebarLayout.module.css";
import menuStyles from "./SidebarMenus.module.css";
import treeStyles from "./SidebarTree.module.css";
import viewStyles from "./SidebarViews.module.css";
import workspaceMenuStyles from "./SidebarWorkspaceMenu.module.css";
import phoneStyles from "./SidebarPhone.module.css";
import wideTouchStyles from "./SidebarWideTouch.module.css";
import listEndStyles from "./SidebarListEnd.module.css";
import foldedSectionStyles from "./SidebarFoldedSections.module.css";
import addMenuStyles from "./SidebarAddMenu.module.css";
import { keysFocusHolder } from "@/lib/lastPress";

// A row or a section's head the keys' focus is in shows its tools (data-keys-within).
for (const holder of [chromeStyles.sectionLabel, viewStyles.shortcutItem, viewStyles.viewRowItem, treeStyles.treeRow]) keysFocusHolder(holder);
// The sidebar carries the pointer's still mark, which its rows' tools wait on (SidebarTree.module.css).
export { holdsHoverStill as sidebarRowToolsWait } from "@/lib/pointerHover";

const modules = [chromeStyles, treeStyles, layoutStyles, menuStyles, viewStyles, workspaceMenuStyles, phoneStyles, wideTouchStyles, listEndStyles, foldedSectionStyles, addMenuStyles];

const keys = new Set(modules.flatMap((module) => Object.keys(module)));

export const styles = Object.fromEntries(
  [...keys].map((key) => [
    key,
    modules.map((module) => module[key]).filter(Boolean).join(" "),
  ]),
) as Record<string, string>;
