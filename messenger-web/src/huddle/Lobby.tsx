// Before joining a huddle: the reader as the others will see them, their
// microphone and camera on or off and which of them, then in.
import { useEffect, useRef, useState } from "react";

import { PlaceTitle } from "./PlaceTitle";
import { Over } from "../Confirm";
import { devicesClosed } from "../devicesHere";
import * as I from "../icons";
import { Avatar } from "../ui";
import type { Words } from "../words";
import { picks, type Room } from "./picks";
import { takeCamera, takeMic } from "./taking";
import { Devices } from "./Devices";
import { canShow } from "./pictures";
import { huddleStartWords, type HuddlePlace } from "./place";
import { canHear } from "./sounds";
import { prefNow } from "../myPrefs";
import { namesTogether } from "../namesSaid";

/** Why a device can't be had, as its refusal says. */
export function whyDevice(error: unknown): "refused" | "none" | "failed" {
  const name = (error as DOMException)?.name;
  return name === "NotAllowedError" || name === "SecurityError" ? "refused" : name === "NotFoundError" ? "none" : "failed";
}

export function Lobby(props: {
  t: Words;
  me: string;
  names: Record<string, string>;
  place: HuddlePlace | null;
  room?: Room;
  onClose: () => void;
  onJoin: (as: { muted: boolean; video: boolean }) => Promise<void>;
}) {
  const { t, me, names, room } = props;
  // 환경설정 › 오디오 및 비디오 "허들에 참여할 때 마이크 음소거하기".
  const [muted, setMuted] = useState(() => prefNow("huddle_join_muted") === "true");
  const [video, setVideo] = useState(false);
  const [mic, setMic] = useState<"" | "refused" | "none" | "failed">("");
  const [why, setWhy] = useState<"" | "refused" | "none" | "failed">("");
  const [camera, setCamera] = useState<MediaStream | null>(null);
  const [going, setGoing] = useState(false);
  const picture = useRef<HTMLVideoElement>(null);
  const closed = devicesClosed();
  const called = typeof RTCPeerConnection !== "undefined";
  const able = called || canHear();
  useEffect(() => {
    if (closed) return;
    let alive = true;
    // Asked for now, so joining waits for nothing; given back at once.
    takeMic(picks().mic).then(
      (stream) => {
        for (const track of stream.getTracks()) track.stop();
        if (alive) setMic("");
      },
      (error) => alive && (setMic(whyDevice(error)), setMuted(true)),
    );
    return () => {
      alive = false;
    };
  }, [closed]);
  useEffect(() => {
    if (!video) return;
    let alive = true;
    let stream: MediaStream | null = null;
    takeCamera(picks().camera).then(
      (taken) => {
        if (!alive) return taken.getTracks().forEach((track) => track.stop());
        stream = taken;
        setCamera(taken);
        setWhy("");
      },
      (error) => alive && (setWhy(whyDevice(error)), setVideo(false)),
    );
    return () => {
      alive = false;
      stream?.getTracks().forEach((track) => track.stop());
      setCamera(null);
    };
  }, [video]);
  useEffect(() => {
    if (picture.current) picture.current.srcObject = camera;
  }, [camera]);
  const here = (room?.participants ?? []).filter((id) => id !== me).map((id) => names[id] ?? "");
  const title = huddleStartWords(t, props.place, Boolean(room));
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-lobby" role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}>
        <h2><PlaceTitle place={props.place} words={(place) => huddleStartWords(t, place, Boolean(room))} /></h2>
        {here.length > 0 && <p className="m-dim">{t("huddleAlready", { count: here.length, names: namesTogether(here) })}</p>}
        {closed ? <p className="m-lobby-why" role="alert">{t("huddleNeedsHttps")}</p> : !able ? <p className="m-lobby-why" role="alert">{t("huddleOldBrowser")}</p> : null}
        {!closed && mic && <p className="m-lobby-why" role="alert">{t(mic === "refused" ? "huddleMicRefused" : mic === "none" ? "huddleMicNone" : "huddleMicFailed")}</p>}
        {why && <p className="m-lobby-why m-lobby-mild" role="alert">{t(why === "refused" ? "huddleCameraRefused" : "huddleCameraNone")}</p>}
        <div className="m-huddle-tile m-lobby-me">
          {camera ? <video ref={picture} autoPlay muted playsInline /> : <Avatar name={names[me] ?? ""} size={96} id={me} />}
          <div className="m-lobby-tools">
            <button type="button" className="m-huddle-tool" aria-pressed={!muted} aria-label={t(muted ? "huddleUnmute" : "huddleMute")} title={t(muted ? "huddleUnmute" : "huddleMute")} disabled={Boolean(mic) || closed} onClick={() => setMuted(!muted)}>
              {muted ? <I.MicOff size={20} /> : <I.Mic size={20} />}
            </button>
            <button type="button" className="m-huddle-tool" aria-pressed={video} aria-label={t(video ? "huddleCameraOff" : "huddleCameraOn")} title={t(video ? "huddleCameraOff" : "huddleCameraOn")} disabled={closed || (!called && !canShow())} onClick={() => setVideo(!video)}>
              {video ? <I.Video size={20} /> : <I.VideoOff size={20} />}
            </button>
          </div>
        </div>
        {!closed && <Devices t={t} known={mic === ""} onPick={() => undefined} />}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={going || !able} aria-busy={going || undefined} onClick={() => (setGoing(true),
            void props.onJoin({ muted: muted || closed, video }).finally(() => setGoing(false)))}>
            <I.Headphones size={16} /> {t(room ? "huddleJoin" : "huddleStart")}
          </button>
        </div>
      </div>
    </Over>
  );
}
