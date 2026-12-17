// Choosing a huddle's theme, as Slack's "Choose a huddle theme": the
// pictures it can have behind its people, the one it has picked, and
// everyone in it seeing the one set.
import { useState } from "react";

import { act } from "../act";
import { Over } from "../Confirm";
import type { Word, Words } from "../words";
import "./themes.css";

export const THEMES: [string, Word][] = [["", "huddleThemePlain"], ["dusk", "huddleThemeDusk"], ["forest", "huddleThemeForest"], ["ocean", "huddleThemeOcean"], ["sunrise", "huddleThemeSunrise"]];

export function ThemePick(props: { t: Words; room: string; theme: string; onClose: () => void }) {
  const { t } = props;
  const [picked, setPicked] = useState(props.theme);
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-huddle-themes" role="dialog" aria-label={t("huddleThemePick")} onClick={(event) => event.stopPropagation()}>
        <h2>{t("huddleThemePick")}</h2>
        <p className="m-dim">{t("huddleThemeSame")}</p>
        <div className="m-huddle-theme-list" role="radiogroup" aria-label={t("huddleThemePick")}>
          {THEMES.map(([name, word]) => (
            <button key={name} type="button" role="radio" aria-checked={picked === name} data-huddle-theme={name} onClick={() => setPicked(name)}>
              <span className="m-huddle-theme-swatch" aria-hidden="true" />
              <span>{t(word)}</span>
            </button>
          ))}
        </div>
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" onClick={() => (props.onClose(), void act("huddles.setTheme", { room: props.room, theme: picked }))}>{t("huddleThemeSet")}</button>
        </div>
      </div>
    </Over>
  );
}
