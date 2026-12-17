// 환경설정 › 언어 및 지역, as Slack's: the language — Leafen's, the one every
// service speaks for the person — the time zone (set by itself from this
// device, or picked), the keyboard's layout the shortcuts' letters are read
// by (keyboardLayout.ts), and spell checking in messages and canvases.
// Slack's translation is left out: Leafen keeps no model of its own.
import { useRef, useState } from "react";
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { cacheLanguagePreference, currentLanguagePreference } from "@leafen/shared-web/languages";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";

import { KEYBOARD_LAYOUTS } from "./keyboardLayout";
import { broadcast } from "./liveBus";
import { setMyPref, useMyPref } from "./myPrefs";
import { OWN_LANGUAGE_NAMES } from "./ownLanguageNames";
import { PrefPick } from "./prefParts";
import { SelectField } from "./SelectField";
import type { Words } from "./words";
import { zoneChoices } from "./zoneList";

const here = () => Intl.DateTimeFormat().resolvedOptions().timeZone;

export function LanguagePreferences({ t, language }: { t: Words; language: string }) {
  const account = loadSession()?.user.id ?? "";
  const [chosen, setChosen] = useState(() => currentLanguagePreference(account));
  const [why, setWhy] = useState("");
  const zone = useMyPref("tz");
  const auto = useMyPref("tz_auto") !== "false";
  const spelled = useMyPref("spellcheck") !== "false";
  // The one picked last: an earlier pick's answer coming after it changes nothing.
  const picked = useRef("");
  const choose = async (preference: string) => {
    const before = chosen;
    picked.current = preference;
    setChosen(preference);
    setWhy("");
    // Spoken at the pick; the account keeps it after, and a refusal turns the screens back.
    broadcast({ type: "language_chosen", preference });
    const answer = await fetchSignedIn("/api/leafen/v1/account/language", { method: "PUT", body: JSON.stringify({ languagePreference: preference }) }).catch(() => null);
    if (picked.current !== preference) return;
    if (answer?.ok) return void cacheLanguagePreference(account, preference);
    setChosen(before);
    setWhy(t("languageFailed"));
    broadcast({ type: "language_chosen", preference: before });
  };
  return (
    <section>
      <h3>{t("prefLanguage")}</h3>
      {/* One following the device reads as the language it speaks now, as Slack's list names only languages. */}
      <select className="m-preferences-select" value={OWN_LANGUAGE_NAMES.some((one) => one.value === chosen) ? chosen : language}
        aria-label={t("prefLanguage")} onChange={(event) => void choose(event.target.value)}>
        {OWN_LANGUAGE_NAMES.map((one) => <option key={one.value} value={one.value} lang={one.value}>{one.label}</option>)}
      </select>
      <p className="m-preferences-note">{t("prefLanguageHint")}</p>
      {why && <p className="m-start-error" role="alert">{why}</p>}
      <hr className="m-preferences-line" />
      <h3>{t("prefTimeZone")}</h3>
      <label className="m-preferences-choice">
        <input type="checkbox" checked={auto} onChange={() => (auto ? void setMyPref("tz_auto", "false") : (void setMyPref("tz_auto", ""), void setMyPref("tz", here())))} />
        <span>{t("prefTimeZoneAuto")}</span>
      </label>
      <div className="m-preferences-zone">
        <SelectField label={t("prefTimeZone")} value={zone || here()} options={zoneChoices(zone || here(), language)} onChange={(value) => void setMyPref("tz", value)} search disabled={auto} />
      </div>
      <p className="m-preferences-note">{t("prefTimeZoneHint")}</p>
      <hr className="m-preferences-line" />
      <h3>{t("prefKeyboardLayout")}</h3>
      <PrefPick name="keyboard_layout" label={t("prefKeyboardLayout")} options={KEYBOARD_LAYOUTS.map(([value, label]) => ({ value, label }))} />
      <hr className="m-preferences-line" />
      <h3>{t("prefSpelling")}</h3>
      <label className="m-preferences-choice">
        <input type="checkbox" checked={spelled} onChange={() => void setMyPref("spellcheck", spelled ? "false" : "")} />
        <span>{t("prefSpellingTick")}</span>
      </label>
    </section>
  );
}
