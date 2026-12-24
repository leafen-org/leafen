// Which microphone, speaker and camera a huddle uses on this computer; at an
// address that gives a page none (devicesHere.ts), that it does.
import { useEffect, useState } from "react";

import { devicesClosed } from "../devicesHere";
import { keep } from "../kept";
import type { Words } from "../words";
import { picks, type Picks } from "./picks";

const KINDS = [
  ["mic", "audioinput", "huddleMicPick"],
  ["speaker", "audiooutput", "huddleSpeakerPick"],
  ["camera", "videoinput", "huddleCameraPick"],
] as const;

export function Devices({ t, known, only, onPick }: { t: Words; known: boolean; only?: (keyof Picks)[]; onPick: (which: keyof Picks, id: string) => void }) {
  const [devices, setDevices] = useState<MediaDeviceInfo[]>([]);
  const [picked, setPicked] = useState(picks);
  const closed = devicesClosed();
  useEffect(() => {
    if (closed) return;
    let alive = true;
    const read = () => void navigator.mediaDevices.enumerateDevices().then((all) => alive && setDevices(all.filter((one) => one.deviceId)));
    read();
    navigator.mediaDevices.addEventListener("devicechange", read);
    return () => {
      alive = false;
      navigator.mediaDevices.removeEventListener("devicechange", read);
    };
  }, [known, closed]);
  if (closed) return <p className="m-menu-note m-huddle-closed">{t("huddleNeedsHttps")}</p>;
  return (
    <div className="m-huddle-devices">
      {KINDS.filter(([which]) => !only || only.includes(which)).map(([which, kind, word]) => {
        const here = devices.filter((one) => one.kind === kind);
        if (here.length === 0) return null;
        return (
          <label key={which}>
            <span>{t(word)}</span>
            <select
              value={here.some((one) => one.deviceId === picked[which]) ? picked[which] : here[0]!.deviceId}
              onChange={(event) => {
                keep(`huddle_${which}`, event.target.value);
                setPicked(picks());
                onPick(which, event.target.value);
              }}
            >
              {here.map((one) => <option key={one.deviceId} value={one.deviceId}>{one.label || t(word)}</option>)}
            </select>
          </label>
        );
      })}
    </div>
  );
}
