// The preview's own keyboard shortcuts (⌘/), as the original's preview lists
// them, in the drive's shortcuts dialog.
import { KeysDialog, type KeyGroup } from "../dialogs/Shortcuts";

const groups: KeyGroup[] = [
  ["shortcuts.navigation", [["preview.keyClose", "Esc"], ["preview.keyPrevious", "←"], ["preview.keyNext", "→"]]],
  ["preview.keysMedia", [["preview.keyPlay", "Enter / Space"], ["preview.keyBack", "⇧←"], ["preview.keyForward", "⇧→"], ["preview.keyLouder", "↑"], ["preview.keyQuieter", "↓"]]],
  ["shortcuts.actions", [["preview.zoomIn", "+ / ="], ["preview.zoomOut", "-"], ["preview.keyOpen", "O"], ["preview.keyStar", "S"], ["preview.keyDownload", "⌘D"], ["preview.keyDetails", "D"]]],
  ["preview.keysDocument", [
    ["preview.keyNextPage", "J"], ["preview.keyPreviousPage", "K"], ["preview.keyPrint", "⌘P"], ["preview.keyFind", "⌘F"], ["preview.keyFindNext", "⌘G"], ["preview.keyFindPrevious", "⇧⌘G"],
  ]],
  ["preview.keysMenus", [["preview.keyFileMenu", "^⌥F"], ["preview.keyViewMenu", "^⌥V"], ["preview.keyInsertMenu", "^⌥I"], ["preview.keyToolsMenu", "^⌥T"], ["preview.keyHelpMenu", "^⌥H"]]],
];

/** What one with no sign-in has of them: no star, details, other apps or menus' keys, which are a person's. */
const theirs = new Set(["preview.keyStar", "preview.keyDetails", "preview.keyOpen"]);
const signedOutGroups: KeyGroup[] = groups
  .filter(([title]) => title !== "preview.keysMenus")
  .map(([title, rows]) => [title, rows.filter(([label]) => !theirs.has(label))]);

export function PreviewShortcuts({ signedOut = false, onClose }: { signedOut?: boolean; onClose?: () => void }) {
  return <KeysDialog groups={signedOut ? signedOutGroups : groups} onClose={onClose} />;
}
