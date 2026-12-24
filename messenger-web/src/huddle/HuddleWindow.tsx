// The huddle itself, its window: its people as tiles — who speaks, who is
// muted, their cameras and the screen someone shares —, the tools along its
// foot, and its thread a press away.
import { useEffect, useRef, useState, useSyncExternalStore, type ReactNode } from "react";

import { PlaceTitle } from "./PlaceTitle";
import { AT, ChannelWordsOf } from "../channelMark";
import { act } from "../act";
import { callMethod, list } from "../api";
import { useCopied } from "../copy";
import { EmojiFace } from "../EmojiFace";
import { EmojiPicker } from "../EmojiPicker";
import { ReadFailed } from "../FailedLine";
import { useMyPref } from "../myPrefs";
import { Confirm } from "../Confirm";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { PeoplePicker } from "../PeoplePicker";
import { Avatar } from "../ui";
import { Catch, Under } from "../Under";
import type { Word, Words } from "../words";
import type { Call } from "./call";
import { Devices } from "./Devices";
import { HuddleThread, type ThreadTools } from "./HuddleThread";
import { CAMERA, SCREEN, type HuddlePerson } from "./lines";
import { huddleTitle, type HuddlePlace } from "./place";
import { ThemePick } from "./ThemePick";
import { WaitingMusic } from "./Waiting";

const STICKERS: [string, Word][] = [["raised_hand", "stickerHand"], ["coffee", "stickerAway"], ["+1", "stickerYes"], ["-1", "stickerNo"], ["white_check_mark", "stickerDone"]];
const WHY: Record<string, Word> = { mic_refused: "huddleMicRefused", mic_none: "huddleMicNone", mic_failed: "huddleMicFailed", camera_refused: "huddleCameraRefused", camera_none: "huddleCameraNone", camera_failed: "huddleCameraNone", screen_failed: "huddleScreenFailed", screen_none: "huddleScreenFailed",
  address: "huddleNeedsHttps", sound_address: "huddleSoundNeedsHttps", sound_old: "huddleOldBrowser" };

/** Someone's picture as it comes. */
function Picture({ call, from, kind, className }: { call: Call; from: number; kind: typeof CAMERA | typeof SCREEN; className?: string }) {
  const place = useRef<HTMLSpanElement>(null);
  useEffect(() => (place.current ? call.show(from, kind, place.current) : undefined), [call, from, kind]);
  return <span ref={place} className={`m-huddle-picture ${className ?? ""}`} />;
}

// How long alone in a huddle before the reader is asked whether to leave.
const ALONE_ASK = 20 * 60 * 1000;

function Own({ stream }: { stream: MediaStream }) {
  const place = useRef<HTMLVideoElement>(null);
  useEffect(() => {
    if (place.current) place.current.srcObject = stream;
  }, [stream]);
  return <video ref={place} autoPlay muted playsInline className="m-huddle-own" />;
}

export function HuddleWindow(props: {
  t: Words;
  language: string;
  call: Call;
  names: Record<string, string>;
  place: HuddlePlace | null;
  thread?: ThreadTools;
  shown: boolean;
  onHide: () => void;
  failed: (why: string) => void;
}) {
  const { t, call, names } = props;
  useSyncExternalStore(call.follow, call.seen);
  const [large, setLarge] = useState(false);
  // Its thread, under the tiles (💬).
  const [threadOpen, setThreadOpen] = useState(false);
  const [menu, setMenu] = useState<"" | "audio" | "video" | "stickers" | "reactions" | "more" | "invite" | "topic" | "theme">("");
  const { said: copied, copy } = useCopied();
  const others = call.people.filter((one) => one.id !== call.me);
  // 허들 모션 off: reactions and effects stay still.
  const still = useMyPref("huddle_motion") === "false";
  // A screen reader told the emoji that come, where the reader lets it (환경설정 › 접근성).
  const readsReactions = useMyPref("reader_huddle_reactions") !== "false";
  // Alone for twenty minutes: asked whether to leave.
  const askAlone = useMyPref("huddle_leave_ask") !== "false";
  const [stillHere, setStillHere] = useState(false);
  const alone = others.length === 0;
  useEffect(() => {
    if (!alone || !askAlone) return;
    const timer = window.setTimeout(() => setStillHere(true), ALONE_ASK);
    return () => window.clearTimeout(timer);
  }, [alone, askAlone, stillHere]);
  const sharing = call.people.find((one) => one.state.screen && one.id !== call.me);
  const title = huddleTitle(t, props.place);
  const tile = (one: HuddlePerson | null) => {
    const own = !one;
    const id = own ? call.me : one.id;
    const n = own ? 0 : one.n;
    const state = own ? call.state : one.state;
    return (
      <div key={id} className="m-huddle-tile" data-speaking={call.speaking.has(n) && !state.muted ? "" : undefined}>
        {own && call.camera ? <Own stream={call.camera} /> : !own && state.video && call.shows ? <Picture call={call} from={one.n} kind={CAMERA} /> : <Avatar name={names[id] ?? ""} size={72} id={id} />}
        {state.sticker && <span className="m-huddle-sticker"><EmojiFace name={state.sticker} /> {t(STICKERS.find(([name]) => name === state.sticker)?.[1] ?? "stickerHand")}</span>}
        <span className="m-huddle-name">{state.muted && <I.MicOff size={14} />} {names[id]}</span>
        <span className="m-huddle-floats" aria-live={readsReactions ? "polite" : "off"}>
          {call.reactions.filter((each) => (own ? each.from === 0 : each.from === one.n)).map((each) => <span key={each.key}><EmojiFace name={each.name} /></span>)}
        </span>
      </div>
    );
  };
  const tool = (word: Word, icon: ReactNode, run: () => void, pressed?: boolean, menuName?: typeof menu) => (
    <button type="button" className="m-huddle-tool" aria-label={t(word)} title={t(word)} aria-pressed={pressed} aria-expanded={menuName ? menu === menuName : undefined} onClick={run}>{icon}</button>
  );
  const toggle = (name: typeof menu) => setMenu(menu === name ? "" : name);
  const link = `${window.location.origin}/messenger/huddle/${call.channel}`;
  return (
    <section className={`m-huddle-window${large ? " m-huddle-large" : ""}${still ? " m-huddle-still" : ""}`} hidden={!props.shown} aria-label={title}
      data-thread={threadOpen && props.thread ? "" : undefined} data-huddle-theme={call.room.theme || undefined}>
      {stillHere && (
        <Confirm t={t} title={t("huddleStillTitle")} help={t("huddleStillBody")} yes={t("huddleStillLeave")} no={t("huddleStillStay")}
          onClose={() => setStillHere(false)} onYes={() => (setStillHere(false), call.leave())} />
      )}
      <header>
        <I.Headphones size={16} />
        <strong><PlaceTitle place={props.place} words={(place) => huddleTitle(t, place)} /></strong>
        {call.room.name && <span className="m-dim">{call.room.name}</span>}
        <span className="m-huddle-corner">
          <button type="button" className="m-icon-button" aria-label={t(large ? "huddleSmaller" : "huddleLarger")} title={t(large ? "huddleSmaller" : "huddleLarger")} onClick={() => setLarge(!large)}>{large ? <I.Shrink size={16} /> : <I.Expand size={16} />}</button>
          <button type="button" className="m-icon-button" aria-label={t("huddleHide")} title={t("huddleHide")} onClick={props.onHide}><I.Caret size={16} /></button>
        </span>
      </header>
      <WaitingMusic t={t} alone={alone} />
      {!call.up && <p className="m-huddle-note" role="status">{t("huddleConnecting")}</p>}
      {call.why && WHY[call.why] && <p className="m-huddle-note m-huddle-bad" role="alert">{t(WHY[call.why]!)}</p>}
      <div className="m-huddle-stage" data-sharing={sharing ? "" : undefined}>
        {sharing && (
          <figure className="m-huddle-screen">
            <Picture call={call} from={sharing.n} kind={SCREEN} />
            <figcaption>{t("huddleSharesScreen", { name: names[sharing.id] ?? "" })}</figcaption>
          </figure>
        )}
        <div className="m-huddle-tiles" data-count={Math.min(call.people.length || 1, 9)}>
          {tile(null)}
          {others.map(tile)}
        </div>
      </div>
      <footer>
        <span className="m-menu-holder">
          {tool(call.state.muted ? "huddleUnmute" : "huddleMute", call.state.muted ? <I.MicOff size={20} /> : <I.Mic size={20} />, () => void call.mute(!call.state.muted), !call.state.muted)}
          <button type="button" className="m-huddle-more" aria-label={t("huddleAudio")} title={t("huddleAudio")} aria-expanded={menu === "audio"} onClick={() => toggle("audio")}><I.CaretUp size={12} /></button>
          {menu === "audio" && <Under label={t("huddleAudio")} onClose={() => setMenu("")}><Devices t={t} known only={["mic", "speaker"]} onPick={(which, id) => void call.pick(which, id)} /></Under>}
        </span>
        {call.shows && (
          <span className="m-menu-holder">
            {tool(call.state.video ? "huddleCameraOff" : "huddleCameraOn", call.state.video ? <I.Video size={20} /> : <I.VideoOff size={20} />, () => void call.video(!call.state.video), Boolean(call.state.video))}
            <button type="button" className="m-huddle-more" aria-label={t("huddleVideo")} title={t("huddleVideo")} aria-expanded={menu === "video"} onClick={() => toggle("video")}><I.CaretUp size={12} /></button>
            {menu === "video" && <Under label={t("huddleVideo")} onClose={() => setMenu("")}><Devices t={t} known only={["camera"]} onPick={(which, id) => void call.pick(which, id)} /></Under>}
          </span>
        )}
        {call.shows && "getDisplayMedia" in (navigator.mediaDevices ?? {}) && tool(call.state.screen ? "huddleStopSharing" : "huddleShare", <I.ScreenShare size={20} />, () => void call.share(!call.state.screen), Boolean(call.state.screen))}
        <span className="m-menu-holder">
          {tool(call.state.sticker === "raised_hand" ? "huddleHandDown" : "huddleHandUp", <EmojiFace name="raised_hand" />, () => call.sticker(call.state.sticker === "raised_hand" ? "" : "raised_hand"), call.state.sticker === "raised_hand")}
          <button type="button" className="m-huddle-more" aria-label={t("huddleStickers")} title={t("huddleStickers")} aria-expanded={menu === "stickers"} onClick={() => toggle("stickers")}><I.CaretUp size={12} /></button>
          {menu === "stickers" && (
            <Under label={t("huddleStickers")} onClose={() => setMenu("")}>
              <p className="m-menu-note">{t("huddleStickersHelp")}</p>
              {STICKERS.map(([name, word]) => (
                <button key={name} type="button" role="menuitemradio" aria-checked={call.state.sticker === name} onClick={() => (setMenu(""),
                  call.sticker(call.state.sticker === name ? "" : name))}><EmojiFace name={name} /> <span>{t(word)}</span></button>
              ))}
            </Under>
          )}
        </span>
        <span className="m-menu-holder">
          {tool("addReaction", <I.Smile size={20} />, () => toggle("reactions"), undefined, "reactions")}
          {menu === "reactions" && <Catch onClose={() => setMenu("")} />}
          {menu === "reactions" && <EmojiPicker t={t} style={{ position: "fixed", bottom: 80, insetInlineEnd: 24 }} onClose={() => setMenu("")} onPick={(name) => (setMenu(""), call.react(name))} />}
        </span>
        {props.thread
          ? tool(threadOpen ? "huddleThreadHide" : "huddleThreadShow", <I.Thread size={20} />, () => setThreadOpen(!threadOpen), threadOpen)
          : tool("huddleThread", <I.Thread size={20} />, () => broadcast({ type: "open_message", channel: call.channel, ts: call.room.thread_root_ts, thread: call.room.thread_root_ts }))}
        <span className="m-menu-holder">
          {tool("moreActions", <I.Kebab size={20} />, () => toggle("more"), undefined, "more")}
          {menu === "more" && (
            <Under label={t("moreActions")} onClose={() => setMenu("")}>
              <button type="button" role="menuitem" onClick={() => setMenu("invite")}><span>{t("invitePeople")}</span></button>
              <button type="button" role="menuitem" onClick={() => (setMenu(""), void copy("link", link))}><span>{t("huddleCopyLink")}</span></button>
              <button type="button" role="menuitem" onClick={() => (setMenu(""), broadcast({ type: "open_message", channel: call.channel, ts: "" }))}>
                <span>{props.place?.channel ? <ChannelWordsOf id={call.channel} said={t("huddleGoChannel", { channel: AT })} name={props.place.name} /> : t("huddleGoThere")}</span>
              </button>
              <div className="m-menu-line" role="separator" />
              <button type="button" role="menuitem" onClick={() => setMenu("topic")}><span>{t("huddleTopic")}</span></button>
              <button type="button" role="menuitem" onClick={() => setMenu("theme")}><span>{t("huddleThemePick")}</span></button>
              <div className="m-menu-line" role="separator" />
              {/* Folded into its band, so the window doesn't stand over them. */}
              <button type="button" role="menuitem" onClick={() => (setMenu(""), props.onHide(), broadcast({ type: "open_preferences", section: "audio" }))}>
                <span>{t("huddlePrefs")}</span> <I.External size={14} />
              </button>
            </Under>
          )}
          {menu === "invite" && <Under label={t("invitePeople")} onClose={() => setMenu("")} plain><Invite t={t} call={call} names={names} onClose={() => setMenu("")} /></Under>}
          {menu === "topic" && (
            <Under label={t("huddleTopic")} onClose={() => setMenu("")} plain>
              <form className="m-huddle-ask" onSubmit={(event) => (event.preventDefault(), setMenu(""), void act("huddles.setTopic", { room: call.room.id, topic: String(new FormData(event.currentTarget).get("topic") ?? "") }))}>
                <input name="topic" autoFocus maxLength={100} defaultValue={call.room.name} placeholder={t("huddleTopicHint")} aria-label={t("huddleTopic")} />
                <button type="submit" className="m-green">{t("save")}</button>
              </form>
            </Under>
          )}
        </span>
        <button type="button" className="m-huddle-leave" onClick={() => call.leave()}><I.LeaveCall size={18} /> {t("leave")}</button>
      </footer>
      {threadOpen && props.thread && (
        <HuddleThread t={t} language={props.language} names={names} tools={props.thread} channel={call.channel} root={call.room.thread_root_ts} />
      )}
      {copied && <p className="m-huddle-note" role="status">{t("linkCopied")}</p>}
      {menu === "theme" && <ThemePick t={t} room={call.room.id} theme={call.room.theme ?? ""} onClose={() => setMenu("")} />}
    </section>
  );
}

/** Rings people of the conversation who aren't in it yet. */
function Invite({ t, call, names, onClose }: { t: Words; call: Call; names: Record<string, string>; onClose: () => void }) {
  const [members, setMembers] = useState<{ id: string; name: string }[]>([]);
  const [picked, setPicked] = useState<string[]>([]);
  const [why, setWhy] = useState("");
  const [asked, setAsked] = useState(0);
  useEffect(() => {
    void callMethod("conversations.members", { channel: call.channel, limit: "1000" }).then((answer) => {
      const found = list<string>(answer, "members");
      setWhy(answer.ok ? "" : answer.error);
      if (found) setMembers(found.filter((id) => !call.room.participants.includes(id)).map((id) => ({ id, name: names[id] ?? id })));
    });
  }, [call, asked]);
  return (
    <form className="m-huddle-ask" onSubmit={(event) => (event.preventDefault(), onClose(), picked.length > 0 && void act("huddles.invite", { room: call.room.id, users: picked.join(",") }))}>
      <PeoplePicker t={t} label={t("invitePeople")} placeholder={t("wfPickPeople")} choices={members} picked={picked} onPick={setPicked} />
      {why && <ReadFailed t={t} why={why} words={t("membersFailed")} onRetry={() => setAsked((now) => now + 1)} />}
      <button type="submit" className="m-green" disabled={picked.length === 0}>{t("huddleRing")}</button>
    </form>
  );
}
