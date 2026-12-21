// What opens the file previewed besides here: in the head, its editor with
// the rest behind ▾, or "Open with ▾" for a kind with none; and the same in
// its File menu. They are those of the item's own menu in the list
// (files/fileMenu.tsx openersOf), after a tab of its own. One in the trash is
// only looked at, as the original's: nothing opens it from here.
import type { ReactNode } from "react";
import type { DriveFile } from "../api";
import type { Actions } from "../files/actions";
import { openEditor, useOpeners } from "../files/editors";
import { openersOf } from "../files/fileMenu";
import { shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import type { MenuItem } from "../Menu";
import { Split } from "./Head";

/** `seen`: the viewer may see the file and not take it, which no app but the preview does. `alone`: shown at its own address. */
export function useOpenWith({ file, seen, alone, editor, actions, openAlone }: {
  file: DriveFile | null; seen: boolean; alone: boolean; /** Its editor is there. */ editor: boolean; actions: Actions; openAlone: () => void;
}): { items: MenuItem[]; button: ReactNode } {
  useOpeners();
  if (!file) return { items: [], button: null };
  const newTab: MenuItem[] = alone ? [] : [{ label: t("menu.newTab"), icon: "open", onSelect: openAlone }];
  if (seen || file.trashed) {
    const button = !alone && (
      <button className="pv-round" aria-label={t("menu.newTab")} title={t("menu.newTab")} onClick={openAlone}>
        <Icon name="open" size={20} />
      </button>
    );
    return { items: newTab, button };
  }
  const items: MenuItem[] = [...newTab, ...(newTab.length ? ["separator" as const] : []), ...openersOf(file, actions)];
  const button = (
    <Split
      label={t(editor ? "preview.openInEditor" : "preview.openWith")}
      icon={editor && <KindIcon kind={shownKind(file)} size={18} />}
      sign={<Icon name="open" size={20} />}
      items={items}
      moreLabel={t("preview.openWith")}
      onClick={editor ? () => openEditor(file) : undefined}
    />
  );
  return { items, button };
}
