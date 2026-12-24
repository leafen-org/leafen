// A code channel made: an agent to choose — one of the apps here that work in
// code channels, chosen already where there is one —, and what to ask of it, in
// a box with its formatting, emoji, @ and files. From a message's menu (코드
// 채널 만들기) the message it is about is under them, and the channel is as
// private as its conversation; made by itself, who sees it is chosen — for
// someone in several workspaces, first the workspace — and it may be named.
// Create (Enter in the box too) makes the agent's code channel, whose first
// message is the asking with the agent called on, and opens it.
import { useContext, useRef, useState } from "react";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import { acted } from "./act";
import { teamHere } from "./address";
import { PlacePicker } from "./PlacePicker";
import { Over } from "./Confirm";
import { Composer, type Taken } from "./Composer";
import { useChannelMaking } from "./guest";
import * as I from "./icons";
import { KitPlaceContext } from "./kit/screen";
import { broadcast, useLive } from "./liveBus";
import type { ShownMessage } from "./Message";
import { RichBlocks, MrkdwnText } from "./MessageText";
import { clockShape } from "./myPrefs";
import { richBlocks } from "./richtext";
import { SelectField } from "./SelectField";
import type { SentFile } from "./sendFiles";
import type { Place } from "./sidebar";
import { Avatar, IconButton } from "./ui";
import type { Words } from "./words";

export function CodeChannelNew(props: {
  t: Words; language: string; me: string; names: Record<string, string>; onClose: () => void;
  // The message it is made from, and its conversation; without one, the workspace's name and those the reader is in.
  message?: ShownMessage;
  channel?: string;
  workspace?: string;
  places?: Place[];
}) {
  const { t, message } = props;
  const apps = useContext(KitPlaceContext);
  const agents = (apps?.offers.apps ?? []).filter((app) => app.is_installed && app.code_channels && app.bot_user);
  const [picked, setAgent] = useState<string | null>(null);
  const agent = picked ?? (agents.length === 1 ? agents[0]!.id : "");
  const several = (props.places?.length ?? 0) > 1;
  const [place, setPlace] = useState(() => props.places?.find((one) => one.id === teamHere())?.id ?? props.places?.[0]?.id ?? "");
  // A guest of many channels makes a private one alone (guest.ts).
  const making = useChannelMaking();
  const [isPrivate, setIsPrivate] = useState(making === "private");
  const [named, setNamed] = useState("");
  const [going, setGoing] = useState(false);
  const take = useRef<(() => Taken) | null>(null);
  const picker = useRef<HTMLInputElement>(null);
  const people = Object.entries(props.names).map(([id, name]) => ({ id, name }));
  // What the server said where it refused (the box's words go back), none where it went.
  async function start(text: string, said?: string, files?: SentFile[]): Promise<string | null> {
    if (!agent || going) return "";
    setGoing(true);
    const answer = await acted("agents.conversations.start", {
      app_id: agent,
      ...(message ? { origin_channel_id: props.channel ?? "", origin_message_ts: message.ts }
        : { is_private: String(isPrivate), name: named.trim(), ...(several && place ? { team_id: place } : {}) }),
      ...(text || said ? { text, blocks: said ?? "" } : {}),
      ...(files?.length ? { files: JSON.stringify(files.map((file) => ({ id: file.id, title: file.title }))) } : {}),
    });
    setGoing(false);
    if (!answer.ok) return String(answer.error ?? "");
    props.onClose();
    broadcast({ type: "open_message", channel: String(answer.channel_id) });
    return null;
  }
  async function create() {
    const asked = take.current?.() ?? "empty";
    if (asked === "refused") return;
    const why = await start(asked === "empty" ? "" : asked.text, asked === "empty" ? undefined : asked.blocks, asked === "empty" ? undefined : asked.files);
    if (why !== null && asked !== "empty") asked.restore(why);
  }
  // Each part by its place among those shown.
  let part = 0;
  const numbered = (words: string) => t("numbered", { number: ++part, words });
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-code-new" role="dialog" aria-label={t("codeChannelMake")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2><I.Code size={20} />{t("codeChannelMake")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-code-new-body">
          {!message && <p className="m-code-new-about">{t("codeNewAbout")}</p>}
          <label className="m-field-label m-code-new-label" htmlFor="m-code-new-agent">{numbered(t("codeChannelAgentPick"))}</label>
          <SelectField id="m-code-new-agent" label={t("codeChannelAgentPick")} value={agent} search placeholder={t("codeChannelAgentPick")}
            options={agents.map((app) => ({ value: app.id, label: app.name }))} onChange={setAgent} />
          {!message && several && (
            <>
              <span className="m-field-label m-code-new-label">{numbered(t("workspaceLabel"))}</span>
              <PlacePicker t={t} places={props.places ?? []} place={place} onPick={setPlace} />
              <p className="m-code-new-help">{t("workspaceChoiceHelp")}</p>
            </>
          )}
          {!message && (
            <fieldset className="m-code-new-seen">
              <legend className="m-field-label m-code-new-label">{numbered(t("visibility"))}</legend>
              <label className="m-choice">
                <input type="radio" name="code-visibility" checked={!isPrivate} disabled={making === "private"} onChange={() => setIsPrivate(false)} />
                <span>{sentencePlaces({ workspace: <b>{several ? props.places?.find((one) => one.id === place)?.name : props.workspace}</b> }, (at) => t("publicTo", at))}</span>
              </label>
              <label className="m-choice">
                <input type="radio" name="code-visibility" checked={isPrivate} onChange={() => setIsPrivate(true)} />
                <span>{t("privateTo")}<small>{t("privateHelp")}</small></span>
              </label>
            </fieldset>
          )}
          <span className="m-field-label m-code-new-label">{numbered(t("codeNewPrompt"))}</span>
          <Composer t={t} language={props.language} people={people} names={props.names} placeholder={t("codeChannelPromptHint")} takeRef={take} toolsAway
            onSend={(text, _also, said) => start(text, said)} onSendFiles={(text, said, files) => start(text, said, files)}
            tools={(_insert, addFiles) => (
              <>
                <IconButton label={t("codeChannelUpload")} onClick={() => picker.current?.click()}><I.CloudUpload size={18} /></IconButton>
                <input ref={picker} type="file" multiple hidden onChange={(event) => (addFiles([...(event.target.files ?? [])]), (event.target.value = ""))} />
              </>
            )} />
          <p className="m-code-new-help">{t("codeChannelHelp")}</p>
          {message ? <About {...props} message={message} /> : (
            <>
              <label className="m-field-label m-code-new-label" htmlFor="m-code-new-name">{numbered(t("codeNewName"))}</label>
              <div className="m-name-field m-code-new-name">
                <input id="m-code-new-name" value={named} maxLength={80} placeholder={t("codeNewNameExample")} onChange={(event) => setNamed(event.target.value)} />
              </div>
              <p className="m-code-new-help">{t("codeNewNameHelp")}</p>
            </>
          )}
        </div>
        <div className="m-modal-buttons">
          <button type="button" className="m-outline" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={!agent || going} onClick={() => void create()}>{t("codeChannelCreate")}</button>
        </div>
      </div>
    </Over>
  );
}

/** The message it is made from, as a card. */
function About({ language, message, names, me }: { language: string; message: ShownMessage; names: Record<string, string>; me: string }) {
  const blocks = richBlocks(message.blocks);
  const name = names[message.user] || message.name;
  return (
    <div className="m-code-new-card">
      <Avatar name={name} id={message.user} size={36} />
      <div>
        <span className="m-shared-name">{name}</span>
        <span className="m-shared-when">{new Intl.DateTimeFormat(language, clockShape()).format(new Date(Number(message.ts) * 1000))}</span>
        <div className="m-text">{blocks.length > 0 ? <RichBlocks blocks={blocks} names={names} me={me} /> : <MrkdwnText text={message.text} names={names} me={me} />}</div>
      </div>
    </div>
  );
}

/** Making one by itself, asked for from the sidebar's section, the sessions' page or the tools. */
export function CodeChannelNewWindow(props: { t: Words; language: string; me: string; names: Record<string, string>; workspace: string; places?: Place[] }) {
  const [open, setOpen] = useState(false);
  useLive((event) => void (event.type === "open_code_new" && setOpen(true)));
  return open && <CodeChannelNew {...props} onClose={() => setOpen(false)} />;
}
