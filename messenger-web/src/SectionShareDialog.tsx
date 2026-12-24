// The window sharing a section with people: who it goes to, each in a direct
// message — or a group the reader has one with —, a note of theirs, and which
// of its channels go with it, all of them as it opens. A private one invites
// them into it for a while, so what that means is asked over the window's foot
// before it goes.
import { useMemo, useRef, useState, type MutableRefObject } from "react";

import { boldWords } from "@leafen/shared-web/sentencePlaces";

import "./sharedSection.css";
import { acted } from "./act";
import { Composer, type Taken } from "./Composer";
import { Over } from "./Confirm";
import type { Group, Person } from "./Frame";
import * as I from "./icons";
import { isOutsider } from "./outsiders";
import { PeoplePicker, type Choice } from "./PeoplePicker";
import type { SharedSectionMessage } from "./sectionsWire.generated";
import { peopleNames } from "./sidebar";
import { Avatar } from "./ui";
import type { Words } from "./words";

/** A channel the reader may share. */
export type ShareableChannel = { id: string; name: string; isPrivate: boolean };

export function SectionShareDialog(props: {
  t: Words;
  language: string;
  // The reader's own, or one shared with them.
  of: Record<string, string>;
  name: string;
  channels: ShareableChannel[];
  people: Person[];
  groups: Group[];
  names: Record<string, string>;
  onClose: () => void;
  onShared: (messages: SharedSectionMessage[]) => void;
}) {
  const { t, channels } = props;
  const [to, setTo] = useState<string[]>([]);
  const [chosen, setChosen] = useState(() => new Set(channels.map((one) => one.id)));
  const [asking, setAsking] = useState(false);
  const [going, setGoing] = useState(false);
  const note: MutableRefObject<(() => Taken) | null> = useRef(null);
  const choices = useMemo((): Choice[] => [
    // Nobody of another organization, alone or in a group: only one's own share channels so.
    ...props.people.filter((one) => !one.me && !one.bot && !one.left && !isOutsider(one.id)).sort((one, other) => (other.latest ?? 0) - (one.latest ?? 0))
      .map((one) => ({ id: one.id, name: one.name, icon: <Avatar name={one.name} size={20} id={one.id} /> })),
    ...props.groups.filter((one) => !one.people.some((person) => isOutsider(person.id)))
      .map((one) => ({ id: one.id, name: one.name || peopleNames(one.people), icon: <span className="m-group-avatar">{one.people.length}</span> })),
  ], [props.people, props.groups]);
  const taken = channels.filter((one) => chosen.has(one.id));
  const hidden = taken.filter((one) => one.isPrivate).length;
  const toggle = (id: string) => setChosen((now) => {
    const next = new Set(now);
    if (!next.delete(id)) next.add(id);
    return next;
  });
  const share = async (asked: boolean) => {
    if (going) return;
    if (hidden > 0 && !asked) return setAsking(true);
    const said = note.current?.();
    if (said === "refused") return;
    setGoing(true);
    const written = typeof said === "object" ? said : undefined;
    const answer = await acted("users.channelSections.share", {
      ...props.of, channel_ids: taken.map((one) => one.id).join(","),
      users: to.filter((id) => id.startsWith("U")).join(","), channel: to.filter((id) => !id.startsWith("U")).join(","),
      ...(written && { text: written.text, ...(written.blocks ? { blocks: written.blocks } : {}) }),
    });
    setGoing(false);
    if (answer.ok) return props.onShared(answer.messages);
    written?.restore(answer.error);
    setAsking(false);
  };
  const title = t("sectionShareTitle", { name: props.name });
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-section-dialog m-section-share" role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}
        onKeyDown={(event) => event.key === "Escape" && !event.defaultPrevented && (event.stopPropagation(), asking ? setAsking(false) : props.onClose())}>
        <div className="m-section-share-body" inert={asking}>
          <div className="m-dialog-head">
            <h2 dir="auto">{title}</h2>
            <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={20} /></button>
          </div>
          <p className="m-section-share-why">{t("sectionShareWhy")}</p>
          <span className="m-field-label">{t("sectionSharePeople")}</span>
          <PeoplePicker t={t} label={t("sectionSharePeople")} placeholder={t("sectionShareFind")} choices={choices} picked={to} autoFocus opens onPick={setTo} />
          <span className="m-field-label">{t("sectionShareNote")}</span>
          <Composer t={t} language={props.language} people={props.people} names={props.names} placeholder={t("sectionShareNoteHint")} takeRef={note} onSend={async () => null} />
          <span className="m-field-label">{t("channels")}</span>
          <div className="m-section-pick-list">
            <label className="m-section-pick-all">
              <input type="checkbox" checked={taken.length === channels.length} ref={(box) => void (box && (box.indeterminate = taken.length > 0 && taken.length < channels.length))}
                onChange={() => setChosen(new Set(taken.length === channels.length ? [] : channels.map((one) => one.id)))} />
              {t("sectionShareEvery")}
            </label>
            {channels.map((one) => (
              <label key={one.id} className="m-section-pick-row">
                <input type="checkbox" checked={chosen.has(one.id)} onChange={() => toggle(one.id)} />
                {one.isPrivate ? <I.Lock size={15} label={t("privateChannelMark")} /> : <I.Hash size={15} />}
                <strong dir="auto">{one.name}</strong>
              </label>
            ))}
          </div>
          <p className="m-section-share-only">{t("sectionShareOnly")}</p>
          <div className="m-dialog-foot">
            <span className="m-dim">{t("pickedCount", { count: taken.length })}</span>
            <button type="button" className="m-outline" onClick={props.onClose}>{t("cancel")}</button>
            <button type="button" className="m-green" disabled={to.length === 0 || taken.length === 0 || going} onClick={() => void share(false)}>{t("share")}</button>
          </div>
        </div>
        {asking && (
          <div className="m-section-share-ask" role="alertdialog" aria-label={t("sectionSharePrivate", { count: hidden }).replaceAll("**", "")}>
            <p>{boldWords(t("sectionSharePrivate", { count: hidden }))}</p>
            <div className="m-dialog-foot">
              <button type="button" className="m-outline" onClick={() => setAsking(false)}>{t("sectionShareEdit")}</button>
              <button type="button" className="m-green" autoFocus disabled={going} onClick={() => void share(true)}>{t("sectionShareYes")}</button>
            </div>
          </div>
        )}
      </div>
    </Over>
  );
}
