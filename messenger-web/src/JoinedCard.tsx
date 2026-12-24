// The card at the end of a channel the reader has just come into — one they
// made, joined or were added to, as they first look at it —: where it goes in
// their sidebar and which of its messages they hear of, chosen from it. It goes
// with its ✕, or as they go on to another conversation: shown once, they have
// read on past their coming in. The two channels a workspace begins with greet
// by themselves (ChannelWelcome.tsx).
import { useEffect, useState, type ReactNode } from "react";

import { useStarterKind } from "./ChannelWelcome";
import { EmojiFace } from "./EmojiFace";
import type { Conversation, FrameProps } from "./Frame";
import { MoveLines, type MovePlaces } from "./HeaderMenus";
import * as I from "./icons";
import { NotifyLines, NotifyMore, notifyChosen, notifyWord } from "./NotifyMenu";
import { useInFront } from "./seen";
import { Under } from "./Under";
import type { ShownMessage } from "./Message";
import type { Words } from "./words";
import "./joinedCard.css";

// How long after it one's coming into a channel is still news, in seconds.
const NEWS = 30 * 24 * 60 * 60;

/** When the reader came into a channel they had read no further than that as it was opened (openedAt), "" else. */
export function cameSince(messages: readonly ShownMessage[], me: string, openedAt: string | undefined): string {
  if (openedAt === undefined) return "";
  const came = messages.filter((one) => one.subtype === "channel_join" && one.user === me).at(-1);
  return came && Number(came.ts) >= Number(openedAt) && Date.now() / 1000 - Number(came.ts) < NEWS ? came.ts : "";
}

/** The time right after a message's. */
const past = (ts: string) => {
  const [seconds, micros = "0"] = ts.split(".");
  return `${seconds}.${String(Math.min(999_999, Number(micros) + 1)).padStart(6, "0")}`;
};

export function JoinedCard(props: {
  t: Words;
  current: Conversation & { kind: "channel" };
  // When the reader came in, and what to call as they have seen up to a time.
  came: string;
  onSeen?: (ts: string) => void;
  starred: boolean;
  onStar?: (add: boolean) => void;
  move?: MovePlaces;
  notify?: FrameProps["notify"];
}) {
  const { t, current, notify } = props;
  const [closed, setClosed] = useState(false);
  const [open, setOpen] = useState<"" | "move" | "notify">("");
  const [more, setMore] = useState(false);
  const starter = useStarterKind(current.id);
  const here = useInFront();
  useEffect(() => {
    if (here) props.onSeen?.(past(props.came));
  }, [here]);
  if (closed || starter) return null;
  const close = () => (setOpen(""), setMore(false));
  const chosen = notifyChosen(notify?.prefs[current.id], notify?.global);
  const onSet: Parameters<typeof NotifyLines>[0]["onSet"] = (how, value, until) => notify?.set(current.id, how, value, until);
  const button = (kind: "move" | "notify", word: ReactNode, label: string, menu: ReactNode) => (
    <span className="m-menu-holder">
      <button type="button" className="m-outline" title={label} aria-haspopup="menu" aria-expanded={open === kind} onClick={() => setOpen(open === kind ? "" : kind)}>
        {word} <I.Caret size={14} />
      </button>
      {open === kind && menu}
    </span>
  );
  // Where it is already, by its own name and mark.
  const place = props.move?.places.find((one) => one.here);
  const where = props.starred ? <><I.Star size={14} /> {t("starredSection")}</> : place ? <>{place.emoji ? <EmojiFace name={place.emoji} /> : <I.BulletList size={14} />} <bdi>{place.name}</bdi></> : t("moveToSection");
  return (
    <section className="m-came" role="listitem">
      <strong><span aria-hidden="true">👋</span> <bdi>{t("joinedCard", { channel: current.name })}</bdi></strong>
      <p>{t("joinedCardAbout")}</p>
      <div className="m-came-buttons">
        {props.onStar && button("move", where, t("starChannel"), (
          <Under label={t("starChannel")} role="menu" className="m-move-menu" onClose={close}>
            <MoveLines t={t} starred={props.starred} onStar={props.onStar} onDone={close} move={props.move} removable />
          </Under>
        ))}
        {notify && button("notify", notifyWord(t, chosen), t("editNotifications"), (
          <Under label={t("editNotifications")} role="menu" className="m-notify-menu" onClose={close}>
            <NotifyLines t={t} chosen={chosen} onSet={onSet} close={close} />
            <div className="m-menu-line" role="separator" />
            <NotifyMore t={t} of={current} open={more} onOpen={() => setMore(true)} onClose={() => setMore(false)} onSet={onSet} close={close} />
          </Under>
        ))}
      </div>
      <button type="button" className="m-icon-button m-came-close" aria-label={t("close")} onClick={() => setClosed(true)}><I.Close size={16} /></button>
    </section>
  );
}
