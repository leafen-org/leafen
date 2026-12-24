// The canvases, lists and workflows linked to in what is being written, and the
// canvases and lists put in beside it (useAttachments.tsx), cards in the box: a canvas or a list with what the people it goes to may then do with
// it — edit it, unless the writer chooses another, or takes the card away —,
// given them as the message is sent, so nobody gets a link they can't open.
import { useEffect, useRef, useState, type MutableRefObject, type RefObject } from "react";

import { callMethod, type Answered } from "./api";
import type { CanvasInfoAnswer } from "./canvasesWire.generated";
import type { Conversation } from "./Frame";
import { GivenFace } from "./GivenFace";
import { cardOf, givenIn, type GivenLink } from "./givenLinks";
import type { Given } from "./GivenShare";
import * as I from "./icons";
import type { ListsInfoAnswer } from "./listsWire.generated";
import { SelectField } from "./SelectField";
import { readShared } from "./sharedSections";
import type { Words } from "./words";
import { WorkflowMark } from "./workflow/WorkflowMark";

type Level = "read" | "write";
type Waiting = GivenLink & { title: string; here: Level | ""; level: Level; mayShare: boolean; image?: string; channels?: number };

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
  // A workflow's link shares nothing: what it starts is the workflow's people's to say.
  if (one.kind === "workflow") {
    const card = await cardOf(one);
    return card && "workflow" in card ? { ...one, title: card.title, image: card.image, here: "", level: "read", mayShare: false } : null;
  }
  // Nor does a shared section's: whoever opens it sees of it what they may.
  if (one.kind === "section") {
    const shared = await readShared(one.id);
    return shared && { ...one, title: shared.name, here: "", level: "read", mayShare: false, channels: shared.channels.length };
  }
  // A canvas's answer or a list's: either's fields, as each may have them.
  const answer: Answered<Partial<CanvasInfoAnswer & ListsInfoAnswer>> = await callMethod(one.kind === "canvas" ? "canvases.info" : "slackLists.info", one.kind === "canvas" ? { canvas_id: one.id } : { list_id: one.id });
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
  // Those put in beside the words, with taking one out.
  put: { kind: "canvas" | "list"; id: string; title: string; remove: () => void }[];
  // Gives what the cards say, as the message is about to go: why it couldn't, or null.
  giveRef: MutableRefObject<(() => (() => Promise<string | null>) | null) | null>;
}) {
  const { t, box, current, me, put } = props;
  const [typed, setTyped] = useState<GivenLink[]>([]);
  const [waiting, setWaiting] = useState<Record<string, Waiting | null>>({});
  const [away, setAway] = useState<string[]>([]);
  const named = useRef("");
  useEffect(() => {
    const editor = box.current;
    if (!editor) return;
    let timer = 0;
    const look = () => {
      const found = givenIn([...[...editor.querySelectorAll("a[href]")].map((link) => (link as HTMLAnchorElement).href), ...(editor.innerText.match(LINK) ?? [])]);
      const now = found.map((one) => one.id).join(" ");
      if (now === named.current) return;
      named.current = now;
      setTyped(found);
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
  const links: GivenLink[] = [...put, ...typed.filter((one) => !put.some((other) => other.id === one.id))];
  const ids = links.map((one) => one.id).join(" ");
  useEffect(() => {
    let here = true;
    for (const one of links) void lookAt(one, current, me).then((found) => here && setWaiting((now) => ({ ...now, [one.id]: found })));
    return () => void (here = false);
  }, [ids, current.id]);
  // One put in stands from the press on, by its name, before what it gives is known.
  const shown = links.flatMap((one): Waiting[] => {
    const placed = put.find((other) => other.id === one.id);
    if (!placed && away.includes(one.id)) return [];
    const known = waiting[one.id];
    return known ? [known] : placed ? [{ kind: placed.kind, id: placed.id, title: placed.title, here: "", level: "write", mayShare: false }] : [];
  });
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
  const take = (id: string) => {
    const placed = put.find((one) => one.id === id);
    if (placed) placed.remove();
    else setAway((now) => [...now, id]);
  };
  if (shown.length === 0) return null;
  return (
    <div className="m-given-waiting">
      {shown.map((one) => (
        <div key={one.id} className="m-given-wait">
          {one.kind === "workflow" ? <WorkflowMark workflow={one} size={36} /> : one.kind === "section" ? <span className="m-shared-section-mark"><I.BulletList size={20} /></span> : <GivenFace kind={one.kind} />}
          <span>
            <strong>{one.title || t("untitled")}</strong>
            {one.mayShare ? (
              <SelectField small label={t("accessLevel")} value={one.level} onChange={(level) => setWaiting((now) => ({ ...now, [one.id]: { ...one, level: level as Level } }))}
                options={[{ value: "write", label: t("mayEdit") }, { value: "read", label: t("mayView") }]} />
            ) : <small>{one.kind === "section" ? t("anChannelCount", { count: one.channels ?? 0 }) : t(one.kind === "list" ? "listWord" : one.kind === "workflow" ? "workflowWord" : "canvas")}</small>}
          </span>
          <button type="button" className="m-attached-remove" aria-label={t("removeFile")} title={t("removeFile")} onClick={() => take(one.id)}><I.Close size={12} /></button>
        </div>
      ))}
    </div>
  );
}
