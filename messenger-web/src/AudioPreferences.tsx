// 환경설정 › 오디오 및 비디오: the camera, microphone and speaker a huddle
// takes on this computer (PrefDevices.tsx); a playing video pinned to a corner;
// joining a huddle muted, warned before a large one, blurred, previewed;
// huddles' motion; music while alone in one and how soon, and being asked after
// 20 minutes. Captions are left out: Leafen keeps no speech model of its own.
import { setMyPref, useMyPref } from "./myPrefs";
import { PrefDevices } from "./PrefDevices";
import { PrefTick } from "./prefParts";
import { SelectField } from "./SelectField";
import type { Words } from "./words";

function Tick(o: { name: string; byDefault: boolean; words: string }) {
  const value = useMyPref(o.name);
  const on = value === "" ? o.byDefault : value === "true";
  return (
    <label className="m-preferences-choice">
      <input type="checkbox" checked={on} onChange={() => void setMyPref(o.name, !on === o.byDefault ? "" : String(!on))} />
      <span>{o.words}</span>
    </label>
  );
}

/** "음악 재생 [1분 후 ▾]": music while alone in a huddle, and how soon. */
function MusicAfter({ t }: { t: Words }) {
  const after = useMyPref("huddle_music_after");
  return (
    <>
      <Tick name="huddle_music" byDefault words={t("prefHuddleMusic")} />
      <div className="m-pref-music">
        <SelectField label={t("prefHuddleMusic")} value={after} onChange={(value) => void setMyPref("huddle_music_after", value)}
          options={[{ value: "now", label: t("prefMusicNow") }, { value: "30s", label: t("prefMusic30s") }, { value: "", label: t("prefMusic1m") }]} />
      </div>
    </>
  );
}

export function AudioPreferences({ t }: { t: Words }) {
  return (
    <section>
      <PrefDevices t={t} />
      <hr className="m-preferences-line" />
      <h3>{t("prefMediaPlaying")}</h3>
      <Tick name="media_corner" byDefault words={t("prefMediaCorner")} />
      <hr className="m-preferences-line" />
      <h3>{t("prefJoiningHuddle")}</h3>
      <Tick name="huddle_join_muted" byDefault={false} words={t("prefJoinMuted")} />
      <Tick name="huddle_large_warn" byDefault words={t("prefHuddleLarge")} />
      <PrefTick name="huddle_blur" byDefault={false} words={t("prefHuddleBlur")} />
      <Tick name="huddle_preview" byDefault words={t("prefHuddlePreview")} />
      <hr className="m-preferences-line" />
      <h3>{t("prefHuddleMotion")}</h3>
      <Tick name="huddle_motion" byDefault words={t("prefHuddleMotionTick")} />
      <hr className="m-preferences-line" />
      <h3>{t("prefHuddleAlone")}</h3>
      <MusicAfter t={t} />
      <Tick name="huddle_leave_ask" byDefault words={t("prefHuddleLeaveAsk")} />
    </section>
  );
}
