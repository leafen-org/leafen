// 환경설정 › 읽음으로 표시: where a conversation opens and what is read then,
// asking before Shift Esc marks everything read, and the keys.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { setMyPref, useMyPref } from "./myPrefs";
import type { Words } from "./words";

// The keys as they are named on this computer.
const MAC = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform);

export function ReadPreferences({ t }: { t: Words }) {
  const start = useMyPref("read_start");
  const asks = useMyPref("confirm_all_read") !== "false";
  return (
    <section>
      <p>{t("readPrefHint")}</p>
      <p className="m-field-label">{t("readPrefOpen")}</p>
      {([["", "readPrefLastRead"], ["newest", "readPrefNewest"], ["newest_keep", "readPrefNewestKeep"]] as const).map(([value, word]) => (
        <label key={value} className="m-preferences-choice">
          <input type="radio" name="read-start" checked={start === value} onChange={() => void setMyPref("read_start", value)} />
          <span>{t(word)}</span>
        </label>
      ))}
      <p className="m-field-label">{t("readPrefAll")}</p>
      <label className="m-preferences-choice">
        <input type="checkbox" checked={asks} onChange={() => void setMyPref("confirm_all_read", asks ? "false" : "")} />
        <span>{t("readPrefConfirm")}</span>
      </label>
      <hr className="m-preferences-line" />
      <h3>{t("readPrefKeys")}</h3>
      <p className="m-preferences-note">{t("readPrefKeyChannel")} <kbd>Esc</kbd></p>
      <p className="m-preferences-note">{t("readPrefKeyAll")} <kbd>Shift</kbd> <kbd>Esc</kbd></p>
      <p className="m-preferences-note">{t("readPrefKeyUnread")} {sentencePlaces({ key: <kbd>{MAC ? "Option" : "Alt"}</kbd> }, (at) => t("readPrefKeyClick", at))}</p>
      <p className="m-preferences-note">{t("readPrefKeysMore", { keys: MAC ? "⌘ + /" : "Ctrl + /" })}</p>
    </section>
  );
}
