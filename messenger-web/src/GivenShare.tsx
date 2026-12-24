// The window sharing a canvas or a list: people and channels it is given to —
// to read or to edit, the one picked told of it in a message if one likes —,
// who has it, whether its owner alone shares it ("고급 설정"), what everyone
// with its link may do, and its link.
import { Fragment, useContext, useMemo, useRef, useState, type KeyboardEvent, type MutableRefObject, type ReactNode } from "react";

import "./givenShare.css";
import { act } from "./act";
import { mayShare } from "./askShare";
import { AT, ChannelWordsOf, MarkOf } from "./channelMark";
import { copyText } from "@leafen/shared-web/copyText";
import { Composer, type Taken } from "./Composer";
import { Confirm, Over } from "./Confirm";
import type { ConversationObject } from "./conversationsWire.generated";
import { useChipPick } from "./chipPick";
import * as I from "./icons";
import type { GivenChannel, GivenUser } from "./listsWire.generated";
import { KitPlaceContext } from "./kit/screen";
import { broadcast } from "./liveBus";
import { channelsByName } from "./nameOrder";
import { calledBy } from "./peopleNames";
import { SelectField } from "./SelectField";
import { sendLink } from "./sendLink";
import { Avatar } from "./ui";
import { PeopleContext } from "./usePeople";
import { useEvery } from "./useEvery";
import type { Words } from "./words";

type Place = { id: string; name: string; channel: boolean };
type Level = "read" | "comment" | "write" | "owner";

/** Whose a canvas or a list is, and whom it is given to. */
export type Given = {
  id: string;
  title?: string;
  owner: string;
  users: GivenUser[];
  channels: GivenChannel[];
  everyone: string;
  // Whether its owner alone may share it.
  owner_shares?: boolean;
  channel_canvas_of?: string;
};

type ShareProps = {
  t: Words;
  kind: "canvas" | "list";
  names: Record<string, string>;
  me: string;
  channelName: (id: string) => string | undefined;
  info: Given;
  // Where it is: its link, and the workspace everyone with it is of.
  link: string;
  workspace: string;
  say: (text: string) => void;
  // One of a list's items shared ("항목 공유"): its link goes in the message,
  // and whoever it is given to may read the whole list, as they are told first.
  item?: string;
  onClose: () => void;
};

export function GivenShare(props: ShareProps) {
  const { t, info, names, me } = props;
  const place = useContext(KitPlaceContext);
  const { users } = useContext(PeopleContext);
  const [step, setStep] = useState<"" | "channels" | "advanced">("");
  const [find, setFind] = useState("");
  // Who and where is found is listed as one types, until Esc puts the list away.
  const [shut, setShut] = useState(false);
  const [at, setAt] = useState(0);
  const [picked, setPicked] = useState<Place[]>([]);
  const [level, setLevel] = useState<Level>("write");
  const [telling, setTelling] = useState(true);
  const [going, setGoing] = useState(false);
  const [asking, setAsking] = useState(false);
  const note: MutableRefObject<(() => Taken) | null> = useRef(null);
  const all = useEvery<ConversationObject>("conversations.list", "channels", { types: "public_channel,private_channel", exclude_archived: "true" });
  const channels = useMemo(() => channelsByName(all.items), [all.items]);
  const mine = info.owner === me;
  const home = info.channel_canvas_of;
  const given = new Set([info.owner, home ?? "", ...info.users.map((one) => one.id), ...info.channels.map((one) => one.id ?? ""), ...picked.map((one) => one.id)]);
  // People or channels are taken at a time, not both.
  const kind = step === "channels" ? true : picked[0]?.channel;
  const wanted = find.trim().toLowerCase();
  const called = (one: Place) => calledBy(one, wanted) || Boolean(users[one.id]?.profile?.email?.toLowerCase().includes(wanted));
  const found: Place[] = !wanted || shut
    ? []
    : [
        ...(kind === true ? [] : Object.entries(names).map(([id, name]) => ({ id, name, channel: false }))),
        ...(kind === false ? [] : channels.map((one) => ({ id: one.id, name: one.name ?? "", channel: true }))),
      ]
        .filter((one) => !given.has(one.id) && called(one))
        .slice(0, 8);
  const methods = props.kind === "canvas" ? "canvases" : "slackLists";
  const named: Record<string, string> = props.kind === "canvas" ? { canvas_id: info.id } : { list_id: info.id };
  const set = (ids: Place[], access: string) =>
    act(`${methods}.access.${access ? "set" : "delete"}`, {
      ...named,
      [ids[0]!.channel ? "channel_ids" : "user_ids"]: ids.map((one) => one.id).join(","),
      ...(access ? { access_level: access } : {}),
    });
  const take = (one: Place) => {
    setPicked((now) => [...now, one]);
    setFind("");
    setAt(0);
    setStep("");
  };
  const chips = useChipPick(picked.length, (index) => setPicked((now) => now.filter((_, other) => other !== index)));
  // ↑ ↓ move among who matches, Enter takes one, then shares; the chips by their keys.
  const onKey = (event: KeyboardEvent<HTMLInputElement>) => {
    if (chips.keys(event) || event.nativeEvent.isComposing) return;
    if (event.key === "Enter" && (found[at] || (!wanted && picked.length > 0))) {
      event.preventDefault();
      if (found[at]) take(found[at]);
      else void give();
    } else if ((event.key === "ArrowDown" || event.key === "ArrowUp") && found.length > 0) {
      event.preventDefault();
      setAt((now) => (now + (event.key === "ArrowDown" ? 1 : found.length - 1)) % found.length);
    } else if (event.key === "Escape" && found.length > 0) {
      event.preventDefault();
      setShut(true);
    }
  };
  const itemLink = props.item && `${props.link}${props.link.includes("?") ? "&" : "?"}record_id=${encodeURIComponent(props.item)}`;
  // An item's link, or the canvas's or the list's.
  const copyLink = () =>
    itemLink
      ? void copyText(itemLink).then((copied) => copied && props.say(t("linkCopied")))
      : broadcast({ type: props.kind === "canvas" ? "copy_canvas_link" : "copy_list_link", file: info.id });
  const give = async (asked = false) => {
    const to = picked.map((one) => one.id);
    if (going) return;
    // An item is shared as its list, to be read: said first.
    if (itemLink && !asked) return setAsking(true);
    if (!(await mayShare("canvas", picked[0]?.channel ? { channels: to } : { people: to }))) return;
    const said = telling ? note.current?.() : undefined;
    if (said === "refused") return;
    setGoing(true);
    const went = await set(picked, itemLink ? "read" : level);
    if (!went && typeof said === "object") said.restore("");
    const told = went && (!telling || (await sendLink(to, itemLink ?? props.link, said)));
    setGoing(false);
    if (went) setPicked([]);
    if (told) props.say(t(itemLink ? "itemShared" : "givenShared"));
  };
  const levels = (value: string, change: (next: string) => void, of: { owner?: boolean; away?: boolean }) => (
    // Its select, ✓ by what is chosen.
    <SelectField small label={t("accessLevel")} value={value} onChange={change} options={[
      { value: "write", label: t("mayEdit") },
      ...(props.kind === "canvas" ? [{ value: "comment", label: t("mayComment") }] : []),
      { value: "read", label: t("mayView") },
      ...(of.owner ? [{ value: "owner", label: t("ownerWord") }] : []),
      ...(of.away ? [{ value: "", label: t("takeAway") }] : []),
    ]} />
  );
  const person = (id: string, access: string) => {
    const name = names[id] ?? id;
    return (
      <li key={id}>
        <Avatar name={name} size={36} id={id} />
        <strong>{id === me ? t("meMark", { name }) : name}</strong>
        {access === "owner" ? <small>{t("ownerWord")}</small> : levels(access, (next) => void set([{ id, name, channel: false }], next), { owner: mine, away: true })}
      </li>
    );
  };
  // A channel it is given to: its name after its mark, over how many are in it.
  const channelIn = (id: string) => {
    const members = channels.find((one) => one.id === id)?.num_members;
    return (
      <span className="m-canvas-share-channel">
        <strong><MarkOf id={id} size={15} />{props.channelName(id) ?? ""}</strong>
        {members !== undefined && <small>{t("huddlesMembers", { count: members })}</small>}
      </span>
    );
  };
  const way = (key: "channels" | "advanced", icon: ReactNode, title: string, about: ReactNode) => (
    <button type="button" className="m-canvas-share-way" onClick={() => (setFind(""), setStep(key))}>
      {icon}
      <span><strong>{title}</strong><small>{about}</small></span>
      <I.CaretRight size={16} />
    </button>
  );
  // Each named with its mark, a private one's lock (channelMark.tsx); one the reader may not see is a private channel.
  const channelNames = [...(home ? [home] : []), ...info.channels.map((one) => one.id)].map((id, at) => (
    <Fragment key={id || `hidden-${at}`}>
      {at > 0 && ", "}
      {id ? <ChannelWordsOf id={id} said={`#${AT}`} name={props.channelName(id) ?? ""} size={13} /> : t("privateChannelMark")}
    </Fragment>
  ));
  const field = (words: string) => (
    <div className="m-canvas-share-field">
      <div className="m-canvas-share-to">
        {picked.map((one, index) => (
          <span key={one.id} className="m-chip" {...chips.chip(index)}>
            {one.channel ? <MarkOf id={one.id} size={16} /> : <Avatar name={one.name} size={20} id={one.id} />}
            {one.name}
            <button type="button" aria-label={t("removeRecipient", { name: one.name })} onClick={() => setPicked((now) => now.filter((other) => other.id !== one.id))}><I.Close size={14} /></button>
          </span>
        ))}
        <input key={step} autoFocus value={find} placeholder={picked.length > 0 ? "" : words} aria-label={words}
          onChange={(event) => (setFind(event.target.value), setShut(false), setAt(0))} {...chips.words} onKeyDown={onKey} />
      </div>
      {step === "" && picked.length > 0 && levels(level, (next) => setLevel(next as Level), { owner: mine && picked.length === 1 && !picked[0]!.channel })}
      {found.length > 0 && (
        <div className="m-menu m-canvas-share-found" role="listbox" aria-label={words}>
          {found.map((one, place) => (
            <button key={one.id} type="button" role="option" aria-selected={place === at} onMouseMove={() => setAt(place)} onClick={() => take(one)}>
              {one.channel ? <MarkOf id={one.id} size={16} /> : <Avatar name={one.name} size={20} id={one.id} />}
              <strong>{one.name}</strong>
              {place === at && <span className="m-suggest-enter">{t("enterKey")}</span>}
            </button>
          ))}
        </div>
      )}
    </div>
  );
  const title = step === "channels" ? t("channelsWord") : step === "advanced" ? t("advancedSettings") : t(props.item ? "shareItem" : props.kind === "canvas" ? "shareCanvas" : "shareList");
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-canvas-share" role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          {step !== "" && <button type="button" className="m-icon-button" aria-label={t("back")} onClick={() => (setFind(""), setStep(""))}><I.CaretLeft size={18} /></button>}
          <h2>{title}<small>{info.title || t(props.kind === "canvas" ? "untitled" : "untitledList")}</small></h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        {step === "advanced" ? (
          <label className="m-canvas-share-tick">
            <input type="checkbox" checked={Boolean(info.owner_shares)} disabled={!mine} onChange={(event) => void act("files.sharing.limit", { file: info.id, owner_only: String(event.target.checked) })} />
            <span><strong>{t("ownerAloneShares")}</strong><small>{t(props.kind === "canvas" ? "ownerAloneSharesCanvas" : "ownerAloneSharesList")}</small></span>
          </label>
        ) : step === "channels" ? (
          <>
            {field(t("shareToChannel"))}
            <ul className="m-canvas-share-list">
              {home && <li>{channelIn(home)}<small>{t("mayEdit")}</small></li>}
              {info.channels.map((one, at) =>
                one.id ? (
                  <li key={one.id}>
                    {channelIn(one.id)}
                    {levels(one.access, (next) => void set([{ id: one.id!, name: "", channel: true }], next), { away: true })}
                  </li>
                ) : <li key={`hidden-${at}`}><span className="m-canvas-share-channel"><strong><I.Lock size={15} />{t("privateChannelMark")}</strong></span></li>,
              )}
            </ul>
          </>
        ) : (
          <>
            {field(t("shareTo"))}
            {picked.length > 0 ? (
              <>
                <label className="m-canvas-share-tick">
                  <input type="checkbox" checked={telling} onChange={(event) => setTelling(event.target.checked)} />
                  <span>{t(picked[0]!.channel ? "shareTellChannel" : "shareTellDm")}</span>
                </label>
                {telling && <Composer t={t} language={place?.language ?? ""} people={(place?.people ?? []).map(({ id, name }) => ({ id, name }))} names={names} placeholder={t("forwardNote")} takeRef={note} />}
              </>
            ) : (
              <>
                <ul className="m-canvas-share-list">
                  {info.owner && person(info.owner, "owner")}
                  {info.users.map((one) => person(one.id, one.access))}
                </ul>
                {channelNames.length > 0 && way("channels", <I.Hash size={20} />, t("channelsWord"), channelNames)}
                {way("advanced", <I.Gear size={20} />, t("advancedSettings"), t("shareLimits"))}
              </>
            )}
            <div className="m-canvas-share-foot">
              <button type="button" className="m-link-button" onClick={copyLink}><I.LinkIcon size={16} /> {t("copyLink")}</button>
              {picked.length > 0 ? (
                <button type="button" className="m-green" disabled={going} onClick={() => void give()}>{t("share")}</button>
              ) : (
                // Who the link opens it to, a select (200 wide, 15px words).
                <SelectField
                  small
                  listLeast={322}
                  value={info.everyone}
                  label={t("anyoneWithLink", { workspace: props.workspace })}
                  onChange={(value) => void act(`${methods}.access.${value ? "set" : "delete"}`, { ...named, everyone: "true", ...(value ? { access_level: value } : {}) })}
                  options={[
                    { value: "", label: t("linkNobody"), icon: <I.Lock size={16} /> },
                    { value: "read", label: t("linkView", { workspace: props.workspace }), icon: <I.Eye size={16} /> },
                    ...(props.kind === "canvas" ? [{ value: "comment", label: t("linkComment", { workspace: props.workspace }), icon: <I.Thread size={16} /> }] : []),
                    { value: "write", label: t("linkEdit", { workspace: props.workspace }), icon: <I.Edit size={16} /> },
                  ]}
                />
              )}
            </div>
          </>
        )}
      </div>
      {asking && (
        <Confirm
          t={t}
          title={t("shareItemAsk", { name: info.title || t("untitledList") })}
          help={t("shareItemAskHelp")}
          yes={t("shareList")}
          danger
          onClose={() => setAsking(false)}
          onYes={() => (setAsking(false), void give(true))}
        />
      )}
    </Over>
  );
}
