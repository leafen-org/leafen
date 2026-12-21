// The canvases and lists linked to in what is being written, as Slack's
// cards in the box: each with what the people it goes to may then do with
// it — edit it, unless the writer chooses another, or takes the card away —,
// given them as the message is sent, so nobody gets a link they can't open.
import { useEffect, useRef, useState, type MutableRefObject, type RefObject } from "react";

import { callMethod } from "./api";
import type { Conversation } from "./Frame";
import { givenIn, type GivenLink } from "./givenLinks";
import type { Given } from "./GivenShare";
import * as I from "./icons";
import { SelectField } from "./SelectField";
import type { Words } from "./words";

type Level = "read" | "write";
type Waiting = GivenLink & { title: string; here: Level | ""; level: Level; mayShare: boolean };

const LINK = /https?:\/\/[^\s<>"]+/g;

// What the people of a conversation may do with one already: "" for nothing,
// or for nothing some of them may.
function levelHere(given: Given, current: Conversation, me: string): Level | "" {
  if (current.kind === "channel") return given.channel_canvas_of === current.id ? "write" : ((given.channels.find((one) => one.id === current.id)?.access as Level | undefined) ?? "");
  const levels = othersOf(current, me).map((id) => (given.owner === id ? "write" : (given.users.find((one) => one.id === id)?.access ?? "")));
  return levels.includes("") ? "" : levels.includes("read") ? "read" : "write";
}

const othersOf = (current: Conversation, me: string) => (current.kind === "dm" ? [current.person.id] : current.kind === "group" ? current.people.map((one) => one.id) : []).filter((id) => id !== me);

async function lookAt(one: GivenLink, current: Conversation, me: string): Promise<Waiting | null> {
  const answer = await callMethod(one.kind === "canvas" ? "canvases.info" : "slackLists.info", one.kind === "canvas" ? { canvas_id: one.id } : { list_id: one.id });
  if (!answer.ok) return null;
  const about = (answer.canvas ?? answer.list) as Given & { title?: string; user?: string; can_share?: boolean };
  const given = { ...about, owner: about.owner ?? about.user ?? "", users: about.users ?? (answer.users as Given["users"]) ?? [], channels: about.channels ?? (answer.channels as Given["channels"]) ?? [] };
  const here = levelHere(given, current, me);
  // One's own space, and a channel's own canvas in it, have nobody to give it to.
  const alone = current.kind !== "channel" && othersOf(current, me).length === 0;
  return { ...one, title: about.title ?? "", here, level: here || "write", mayShare: Boolean(about.can_share) && !alone && !given.channel_canvas_of };
}

export function GivenInBox(props: {
  t: Words;
  box: RefObject<HTMLDivElement | null>;
  current: Conversation;
  me: string;
  // Gives what the cards say, as the message is about to go: why it couldn't, or null.
  giveRef: MutableRefObject<(() => (() => Promise<string | null>) | null) | null>;
}) {
  const { t, box, current, me } = props;
  const [links, setLinks] = useState<GivenLink[]>([]);
  const [waiting, setWaiting] = useState<Record<string, Waiting | null>>({});
  const [away, setAway] = useState<string[]>([]);
  const named = useRef("");
  useEffect(() => {
    const editor = box.current;
    if (!editor) return;
    let timer = 0;
    const look = () => {
      // A workflow's link shares nothing: what it starts is the workflow's people's to say.
      const found = givenIn([...[...editor.querySelectorAll("a[href]")].map((link) => (link as HTMLAnchorElement).href), ...(editor.innerText.match(LINK) ?? [])]).filter((one) => one.kind !== "workflow");
      const now = found.map((one) => one.id).join(" ");
      if (now === named.current) return;
      named.current = now;
      setLinks(found);
      if (!now) setAway([]);
    };
    const soon = () => {
      window.clearTimeout(timer);
      timer = window.setTimeout(look, 250);
    };
    soon();
    const seen = new MutationObserver(soon);
    seen.observe(editor, { childList: true, characterData: true, subtree: true });
    return () => {
      window.clearTimeout(timer);
      seen.disconnect();
    };
  }, [box]);
  const ids = links.map((one) => one.id).join(" ");
  useEffect(() => {
    let here = true;
    for (const one of links) void lookAt(one, current, me).then((found) => here && setWaiting((now) => ({ ...now, [one.id]: found })));
    return () => void (here = false);
  }, [ids, current.id]);
  const shown = links.flatMap((one) => (away.includes(one.id) ? [] : (waiting[one.id] ?? [])));
  // Taken as it stands when the box is emptied, done once the message goes.
  props.giveRef.current = () => {
    const giving = shown.filter((one) => one.mayShare && one.level !== one.here);
    if (giving.length === 0) return null;
    return async () => {
      for (const one of giving) {
        const to: Record<string, string> = current.kind === "channel" ? { channel_ids: current.id } : { user_ids: othersOf(current, me).join(",") };
        const answer = await callMethod(one.kind === "canvas" ? "canvases.access.set" : "slackLists.access.set", { ...(one.kind === "canvas" ? { canvas_id: one.id } : { list_id: one.id }), access_level: one.level, ...to });
        if (!answer.ok) return answer.error;
      }
      return null;
    };
  };
  if (shown.length === 0) return null;
  return (
    <div className="m-given-waiting">
      {shown.map((one) => (
        <div key={one.id} className="m-given-wait">
          <span className="m-file-mark">{one.kind === "list" ? <I.ListTable size={18} /> : <I.Canvas size={18} />}</span>
          <span>
            <strong>{one.title || t("untitled")}</strong>
            {one.mayShare ? (
              <SelectField small label={t("accessLevel")} value={one.level} onChange={(level) => setWaiting((now) => ({ ...now, [one.id]: { ...one, level: level as Level } }))}
                options={[{ value: "write", label: t("mayEdit") }, { value: "read", label: t("mayView") }]} />
            ) : <small>{t(one.kind === "list" ? "listWord" : "canvas")}</small>}
          </span>
          <button type="button" className="m-icon-button" aria-label={t("removeFile")} title={t("removeFile")} onClick={() => setAway((now) => [...now, one.id])}><I.Close size={14} /></button>
        </div>
      ))}
    </div>
  );
}
