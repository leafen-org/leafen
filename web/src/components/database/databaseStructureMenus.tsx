import { useState, type ReactNode } from "react";
import { ConvertIcon, DotsHorizontal } from "@/icons/leafen";
import { i18next } from "@/i18n";
import { popoverAnchorOf } from "@/lib/popoverPlacement";
import {
  DatabaseMoreSettingsMenu, DatabaseMoreSettingsSheet, DatabaseTypeSwitchMenu, DatabaseTypeSwitchSheet, type DatabaseSettingsStart,
} from "./DatabaseMoreSettingsMenu";
import type { databaseViewLabels } from "./databaseViewLabels";
import { DatabaseViewSettingsItem as Item } from "./DatabaseViewSettingsItem";
import type { ViewSettingsRow } from "./ViewSettingsList";

/**
 * "유형 전환 ›" and "추가 설정 ›" among a view's settings, each a list under its
 * row — a phone's a half sheet — whose choice opens its setting in the panel
 * (`onPick`), and "작업 데이터베이스로 전환"'s window in the middle. A task
 * database's "유형 전환" turns it back, dimmed for whoever may not.
 */
export function useDatabaseStructureMenus({ labels, sourceLocked, layoutTab, taskDatabase, subitems, dependencies, wiki, phone, sheetLayer,
  onPick, onClose, onEditLayout, onRevertTaskDatabase, renderTaskConversion }: {
  labels: ReturnType<typeof databaseViewLabels>;
  sourceLocked: boolean; layoutTab: boolean; taskDatabase: boolean; subitems: boolean; dependencies: boolean; wiki: boolean; phone: boolean; sheetLayer: number;
  onPick(start: DatabaseSettingsStart): void;
  /** Closes the settings, as "페이지 레이아웃 사용자 지정" does. */
  onClose(): void;
  onEditLayout?(): void;
  onRevertTaskDatabase?(): void;
  renderTaskConversion?(close: () => void): ReactNode;
}): { rows: ViewSettingsRow[]; menus: ReactNode } {
  const [moreMenu, setMoreMenu] = useState<DOMRect | null>(null);
  const [typeMenu, setTypeMenu] = useState<DOMRect | null>(null), [taskConverting, setTaskConverting] = useState(false);
  const pickType = (start: DatabaseSettingsStart) => { setTypeMenu(null); onPick(start); };
  const more = {
    subitemsOn: subitems, taskDatabase, dependenciesOn: dependencies, wiki, onClose: () => setMoreMenu(null),
    onLayout: onEditLayout && (() => { setMoreMenu(null); onClose(); onEditLayout(); }),
    onPick: (start: DatabaseSettingsStart) => { setMoreMenu(null); onPick(start); },
  };
  return {
    rows: [
      ["convert-type", !layoutTab && (taskDatabase ? (
        <Item icon={<ConvertIcon size="regular" />} label={i18next.t("databaseTasks:revertTaskDatabase")} marker="revertTaskDatabase"
          next={false} disabled={sourceLocked || !onRevertTaskDatabase} onClick={() => onRevertTaskDatabase?.()} />
      ) : (
        <Item icon={<ConvertIcon size="regular" />} label={labels.convertType} marker="convertType" disabled={sourceLocked} expanded={typeMenu !== null}
          onClick={(event) => setTypeMenu(popoverAnchorOf(event.currentTarget))} />
      ))],
      ["more-settings", <Item icon={<DotsHorizontal size="regular" />} label={labels.moreSettings} marker="settings" disabled={sourceLocked} expanded={moreMenu !== null}
        onClick={(event) => setMoreMenu(popoverAnchorOf(event.currentTarget))} />],
    ],
    menus: <>
      {taskConverting && renderTaskConversion ? renderTaskConversion(() => setTaskConverting(false)) : null}
      {typeMenu && (phone ? (
        <DatabaseTypeSwitchSheet taskDatabase={taskDatabase} zIndex={sheetLayer + 1} onClose={() => setTypeMenu(null)} onPick={pickType} />
      ) : (
        <DatabaseTypeSwitchMenu anchor={typeMenu} taskDatabase={taskDatabase} onClose={() => setTypeMenu(null)}
          onPick={(start) => {
            // Its window in the middle, over these settings.
            if (start === "taskDatabase" && !taskDatabase && renderTaskConversion) { setTypeMenu(null); setTaskConverting(true); return; }
            pickType(start);
          }} />
      ))}
      {moreMenu && (phone ? <DatabaseMoreSettingsSheet {...more} zIndex={sheetLayer + 1} /> : <DatabaseMoreSettingsMenu {...more} anchor={moreMenu} />)}
    </>,
  };
}
