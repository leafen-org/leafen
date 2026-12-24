import { mergeStyleModules } from "@/lib/styleModules";
import panel from "./DatabaseViewSettingsPanel.module.css";
import settingValueRow from "./DatabaseSettingValueRow.module.css";
import mapSettings from "./DatabaseMapSettings.module.css";

/** The view settings panel's sheet: its own module and the settings rows' name-and-value rule it shares with the
 *  settings screens' choice rows (databaseSheet), in this order, and where a map's "높이" starts. */
const viewSettingsSheet = mergeStyleModules(panel, settingValueRow, mapSettings);

export default viewSettingsSheet;
