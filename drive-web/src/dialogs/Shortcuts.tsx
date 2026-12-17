// The keyboard shortcuts dialog (⌘/), as the original's: 600 across, its
// title beside a close button, a round field that narrows the list as one
// types (what matches bold), one list of the groups' lines with each line's
// keys boxed one by one at its end, and at its foot the way to the guide's
// part on the keyboard. The keys are those the drive answers (shell/keys.ts,
// files/listKeys.ts); the preview lists its own in the same dialog.
import { useState } from "react";
import { t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { guideUrl, openOutside } from "../shell/guide";
import { mac } from "../shell/keys";
import { useDrive, useDriveIfAny } from "../state";
import { Dialog } from "./Dialog";

/** A group's name and its lines: what a key does, and its keys — "/" between choices, a space between presses one after another. */
export type KeyGroup = [MessageKey, [MessageKey, string][]];

function groups(hangul: boolean): KeyGroup[] {
  return [
    ["shortcuts.selection", [
      ["sc.down", "↓"], ["sc.up", "↑"], ["sc.right", "→"], ["sc.left", "←"], ["sc.toggle", "⇧Space"],
      ["sc.extendDown", "⇧↓"], ["sc.extendUp", "⇧↑"], ["sc.extendRight", "⇧→"], ["sc.extendLeft", "⇧←"],
      ["sc.moveDown", "⌘↓"], ["sc.moveUp", "⌘↑"], ["sc.moveRight", "⌘→"], ["sc.moveLeft", "⌘←"],
      ["sc.all", "⌘A"], ["sc.clear", "Esc"], ["sc.copy", "⌘C"], ["sc.copyTitles", "⇧⌘C"], ["sc.cut", "⌘X"], ["sc.paste", "⌘V"], ["sc.pasteShortcut", "⇧⌘V"],
    ]],
    ["shortcuts.navigation", [
      ["sc.goNav", "⌥G N / ⌥G F"], ["sc.goItems", "⌥G I"], ["sc.goPage", "⌥G C"], ["sc.goDetails", "⌥G D"], ["sc.goUploads", "⌥G U"], ["sc.goDownloads", "⌥G A"], ["sc.goTop", "⌥G T"],
      ["sc.goUp", "⌥G P / ⌥↑"], ["sc.nextRegion", "⌘F6"], ["sc.previousRegion", "⇧⌘F6"], ["sc.filters", "⇧⌘F"],
    ]],
    ["shortcuts.application", [
      ["sc.showShortcuts", "⌘/"], ["sc.details", "⌥V D"], ["sc.activity", "⌥V A"], ["sc.approvals", "⌥V E"], ["sc.layout", "⌥V L"], ["sc.search", "/"], ["sc.suggest", "'"],
      ["sc.density", "^T Q"], ["sc.lastMessage", "⌥G K"],
    ]],
    ["shortcuts.create", [
      ["sc.newFolder", "^C F"], ["sc.newWord", "^C T"], ["sc.newPowerpoint", "^C P"], ["sc.newExcel", "^C S"],
      ...(hangul ? ([["sc.newHangul", "^C H"]] as KeyGroup[1]) : []),
    ]],
    ["shortcuts.upload", [["sc.uploadFile", "^C U"], ["sc.uploadFolder", "^C I"]]],
    ["shortcuts.menus", [["sc.newMenu", "^N"], ["sc.more", mac ? "^A / ⇧F10" : "⇧F10"], ["sc.folderMenu", "^⇧A"], ["sc.sort", "^R"], ["sc.settings", "⇧⌘S"]]],
    ["shortcuts.actions", [
      ["sc.open", "↵"], ["sc.openNewTab", "⌘↵"], ["sc.rename", "⌥⌘E / F2"], ["sc.share", "⌥⌘A"], ["sc.preview", "⌥⌘P"], ["sc.delete", "Delete / ⇧3"],
      ["sc.move", "⌥⌘M"], ["sc.shortcut", "^⌘R"], ["sc.star", "⌥⌘S"], ["sc.undo", "⌘Z"], ["sc.redo", "⌘Y"], ["sc.hoverCard", "⌥→"],
    ]],
  ];
}

export function ShortcutsDialog() {
  const { settings } = useDrive();
  return <KeysDialog groups={groups(settings.hangulFiles === true)} />;
}

/** A modifier's name off a Mac, where it has no mark of its own. */
const modifiers: Record<string, string> = { "⌘": "Ctrl", "^": "Ctrl", "⌥": "Alt", "⇧": "Shift" };

/** One press's keys, each in a box of its own as the original's: its modifiers one by one, then the key. */
function pressed(press: string): string[] {
  const keys: string[] = [];
  let rest = press;
  while (rest.length > 1 && rest[0] in modifiers) {
    keys.push(mac ? rest[0] : modifiers[rest[0]]);
    rest = rest.slice(1);
  }
  return [...keys, rest];
}

/** A line's words, what was searched for in them bold. */
function Said({ text, wanted }: { text: string; wanted: string }) {
  const at = wanted ? text.toLowerCase().indexOf(wanted) : -1;
  if (at < 0) return <>{text}</>;
  return <>{text.slice(0, at)}<b>{text.slice(at, at + wanted.length)}</b>{text.slice(at + wanted.length)}</>;
}

function Keys({ keys }: { keys: string }) {
  return (
    <span className="keys-keys">
      {keys.split(" / ").map((choice, index) => (
        <span key={index} className="keys-keys">
          {index > 0 && <span>{t("shortcuts.or")}</span>}
          {choice.split(" ").map((press, step) => (
            <span key={step} className="keys-keys">
              {step > 0 && <span>{t("shortcuts.next")}</span>}
              {pressed(press).map((key, at) => <kbd key={at}>{key}</kbd>)}
            </span>
          ))}
        </span>
      ))}
    </span>
  );
}

/** `onClose`: where no drive is open, as a file read with no sign-in, what closes it. */
export function KeysDialog({ groups: all, onClose }: { groups: KeyGroup[]; onClose?: () => void }) {
  const drive = useDriveIfAny();
  const closeDialog = onClose ?? drive?.closeDialog ?? (() => undefined);
  const [text, setText] = useState("");
  const wanted = text.trim().toLowerCase();
  const shown = all
    .map(([title, rows]) => [title, rows.filter(([label]) => !wanted || t(label).toLowerCase().includes(wanted))] as KeyGroup)
    .filter(([, rows]) => rows.length);
  const title = (
    <>
      <span>{t("shortcuts.title")}</span>
      <button className="icon-button keys-close" aria-label={t("shortcuts.close")} onClick={closeDialog}>
        <Icon name="close" size={22} />
      </button>
    </>
  );
  return (
    <Dialog wide="keys" title={title} onClose={closeDialog}>
      <label className="keys-search">
        <Icon name="search" size={24} />
        <input type="search" autoFocus placeholder={t("shortcuts.search")} aria-label={t("shortcuts.search")} value={text} onChange={(event) => setText(event.target.value)} />
      </label>
      <div className="keys-list">
        {shown.map(([group, rows]) => (
          <table key={group}>
            <thead>
              <tr>
                <th scope="col" colSpan={2}>{t(group)}</th>
              </tr>
            </thead>
            <tbody>
              {rows.map(([label, keys]) => (
                <tr key={label}>
                  <th scope="row"><Said text={t(label)} wanted={wanted} /></th>
                  <td><Keys keys={keys} /></td>
                </tr>
              ))}
            </tbody>
          </table>
        ))}
        {!shown.length && <p className="muted keys-none">{t("shortcuts.none")}</p>}
      </div>
      <div className="keys-foot">
        <button className="text-button keys-guide" onClick={() => openOutside(guideUrl("selecting-and-the-keyboard"))}>
          <Icon name="open" size={18} /> {t("shortcuts.guide")}
        </button>
      </div>
    </Dialog>
  );
}
