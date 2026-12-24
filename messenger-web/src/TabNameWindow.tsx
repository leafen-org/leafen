// "탭 이름 바꾸기" of a canvas's, a list's or a file's tab: a name of its own at
// that conversation's top, or none for the file's.
import { useState } from "react";

import { act } from "./act";
import { ClearableInput } from "./ClearableInput";
import { FolderWindow } from "./FolderWindows";
import type { Tab } from "./useTabs";
import type { Words } from "./words";

export function TabNameWindow(o: { t: Words; channel: string; tab: Tab; onClose: () => void }) {
  const { t, tab } = o;
  const [label, setLabel] = useState(tab.label || tab.title);
  const save = () => act("conversations.tabs.rename", { channel: o.channel, tab_id: tab.id, label: label.trim() === tab.title ? "" : label.trim() });
  return (
    <FolderWindow t={t} title={t("renameTab")} yes={t("save")} ready onClose={o.onClose} onSave={save}>
      <label className="m-field-label" htmlFor="m-tab-name">{t("tabName")}</label>
      <ClearableInput t={t} id="m-tab-name" value={label} placeholder={tab.title || t("untitled")} onChange={setLabel} />
      <p className="m-field-help">{t("tabNameHelp")}</p>
    </FolderWindow>
  );
}
