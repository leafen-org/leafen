// Music for the one person in a huddle, as Slack's: after a while alone
// (환경설정 › 오디오 및 비디오 "허들에 혼자 있을 때..."), a tune at the top of
// the window — its name to pick another or none, and a button to turn it
// off for this huddle. Someone coming stops it.
import { useEffect, useRef, useState } from "react";

import * as I from "../icons";
import { setMyPref, useMyPref } from "../myPrefs";
import { Under } from "../Under";
import type { Word, Words } from "../words";
import { picks } from "./call";
import { isTune, Music, TUNES, type Tune } from "./music";
import "./music.css";

const NAMES: Record<Tune, Word> = { smooth_jazz: "tuneSmoothJazz", subway_music: "tuneSubway", whistle_tune: "tuneWhistle", nature_meditation: "tuneNature" };
// How long alone before it plays: "" a minute, as by default.
const AFTER: Record<string, number> = { "": 60_000, now: 0, "30s": 30_000 };

export function WaitingMusic({ t, alone }: { t: Words; alone: boolean }) {
  const on = useMyPref("huddle_music") !== "false";
  const after = AFTER[useMyPref("huddle_music_after")] ?? AFTER[""]!;
  const picked = useMyPref("huddle_music_tune");
  const tune: Tune = isTune(picked) ? picked : "smooth_jazz";
  // Turned off for this huddle.
  const [off, setOff] = useState(false);
  const [playing, setPlaying] = useState(false);
  const [menu, setMenu] = useState(false);
  const music = useRef<Music | null>(null);
  const tuneNow = useRef(tune);
  tuneNow.current = tune;
  useEffect(() => {
    if (!alone || !on || off) return;
    const timer = window.setTimeout(() => {
      music.current = new Music(tuneNow.current, picks().speaker);
      setPlaying(true);
    }, after);
    return () => {
      window.clearTimeout(timer);
      music.current?.stop();
      music.current = null;
      setPlaying(false);
    };
  }, [alone, on, off, after]);
  useEffect(() => {
    if (music.current && music.current.tune !== tune) music.current.play(tune);
  }, [tune]);
  if (!playing) return null;
  return (
    <div className="m-huddle-music" role="group" aria-label={t("huddleMusicPlayer")}>
      <span className="m-menu-holder">
        <button type="button" className="m-huddle-music-tune" aria-expanded={menu} aria-label={t("huddleMusicSettings", { tune: t(NAMES[tune]) })} onClick={() => setMenu(!menu)}>
          <span aria-hidden="true">♫</span> {t(NAMES[tune])} <I.Caret size={12} />
        </button>
        {menu && (
          <Under label={t("huddleMusicPlayer")} onClose={() => setMenu(false)}>
            {TUNES.map((one) => (
              <button key={one} type="button" role="menuitemradio" aria-checked={one === tune} onClick={() => (setMenu(false), void setMyPref("huddle_music_tune", one === "smooth_jazz" ? "" : one))}>
                <span>{t(NAMES[one])}</span>
              </button>
            ))}
            <div className="m-menu-line" role="separator" />
            <button type="button" role="menuitem" onClick={() => (setMenu(false), void setMyPref("huddle_music", "false"))}><span>{t("huddleMusicNever")}</span></button>
          </Under>
        )}
      </span>
      <button type="button" className="m-huddle-music-off" onClick={() => setOff(true)}>
        <I.Stop size={14} /> {t("huddleMusicOff")}
      </button>
    </div>
  );
}
