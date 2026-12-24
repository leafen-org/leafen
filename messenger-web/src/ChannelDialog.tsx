// The dialog making a channel: its name (lower case and hyphens as one types,
// at most 80), then who sees it — and, for a reader in several workspaces of
// the organization, first the workspace it is made in. Made, the channel opens
// at once, and whom to add to it is asked over it (AddPeople.tsx).
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useState } from "react";

import { AddPeople } from "./AddPeople";
import { teamHere } from "./address";
import { useChannelMaking } from "./guest";
import { callMethod } from "./api";
import { PrefixHints, prefixHints, usePrefixes } from "./channelPrefixes";
import { AT, ChannelWords } from "./channelMark";
import { whyWords } from "./FailedLine";
import type { Person } from "./Frame";
import * as I from "./icons";
import type { Place } from "./sidebar";
import type { Words } from "./words";
import { PlacePicker } from "./PlacePicker";

type Made = { id: string; name: string; isPrivate: boolean };

// A name as the dialog makes it while one types.
function channelName(typed: string): string {
  return typed.toLowerCase().replace(/\s/g, "-").slice(0, 80);
}

export function ChannelDialog(props: {
  t: Words;
  workspace: string;
  people: Person[];
  me: string;
  // The workspaces the reader is in, and the one offered first (the open
  // channel's): with more than one, the dialog asks which first.
  places?: Place[];
  place?: string;
  org?: string;
  onClose: () => void;
  // Made: it opens. Then people were added to it, all of them making it one newcomers come into.
  onMade: (made: Made) => void;
  onAdded: (madeDefault: boolean) => void;
}) {
  const { t, people, me, onClose } = props;
  const several = (props.places?.length ?? 0) > 1;
  const [place, setPlace] = useState(() => props.places?.find((one) => one.id === props.place)?.id ?? props.places?.[0]?.id ?? "");
  const chosenPlace = props.places?.find((one) => one.id === place);
  const workspace = several ? (chosenPlace?.name ?? props.workspace) : props.workspace;
  // 0 is the workspace's step, asked only of a reader in several.
  const [step, setStep] = useState<0 | 1 | 2>(several ? 0 : 1);
  const stepWords = (at: number) => (several ? t("stepOfThree", { step: at + 1 }) : t("stepOf", { step: at }));
  const [name, setName] = useState("");
  // The workspace's channel prefixes the name so far begins (channelPrefixes.tsx),
  // listed until a press beside them; typing lists them again.
  const [hinting, setHinting] = useState(true);
  const prefixes = usePrefixes();
  const hints = hinting ? prefixHints(prefixes, name) : [];
  // A guest of many channels makes a private one alone (guest.ts).
  const making = useChannelMaking();
  const [isPrivate, setIsPrivate] = useState(making === "private");
  const [refusal, setRefusal] = useState("");
  const [made, setMade] = useState<Made | null>(null);
  const [busy, setBusy] = useState(false);
  // Its name taken away again: said under the field in place of what it is for.
  const [emptied, setEmptied] = useState(false);

  async function create() {
    setBusy(true);
    setRefusal("");
    const answer = await callMethod("conversations.create", { name, is_private: isPrivate ? "true" : "false", ...(several && place ? { team_id: place } : {}) });
    setBusy(false);
    if (!answer.ok) {
      setRefusal(answer.error === "name_taken" ? t("nameTaken") : whyWords(t, answer.error));
      setStep(1);
      return;
    }
    const channel = { id: answer.channel.id, name: answer.channel.name ?? name, isPrivate };
    setMade(channel);
    props.onMade(channel);
  }

  // Everyone goes in but whoever can't; the channel is then one more of those newcomers come into, those there are staying.
  async function addEveryone(channel: string): Promise<string> {
    const others = people.filter((person) => person.id !== me).map((person) => person.id);
    if (others.length > 0) {
      const invited = await callMethod("conversations.invite", { channel, users: others.join(","), force: "true" });
      if (!invited.ok) return invited.error;
    }
    const answer = await callMethod("admin.settings.addDefaultChannels", { team_id: teamHere(), channel_ids: channel });
    props.onAdded(answer.ok);
    return "";
  }

  if (made) {
    // In an organization of several workspaces its own workspace's people alone, found by name; a
    // private channel's by name too. A public one may take everyone at once.
    const placed = several ? { org: chosenPlace?.name ?? props.org, teams: place ? [place] : undefined } : {};
    return <AddPeople t={t} channel={made} people={people} members={[me]} {...placed} isPrivate={isPrivate} outside={!several}
      workspace={workspace} inviter={people.find((person) => person.id === me)?.name}
      everyone={isPrivate || several ? undefined : { count: people.length, chosen: true, add: () => addEveryone(made.id) }}
      title={<ChannelWords said={t("addPeopleTo", { channel: AT })} name={made.name} locked={isPrivate} size={18} />} onSkip={onClose} onClose={onClose} onAdded={() => props.onAdded(false)} />;
  }
  return (
    <div className="m-modal-back" role="presentation" onClick={onClose}>
      <div className="m-modal m-channel-dialog" role="dialog" aria-label={t("createChannel")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <div>
            <h2>{t("createChannel")}</h2>
            {/* Its mark as the choice below has it: a lock once private is chosen. */}
            {step === 2 && <p className="m-dialog-sub-small"><ChannelWords said={`# ${AT}`} name={name} locked={isPrivate} /></p>}
          </div>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}>
            <I.Close size={18} />
          </button>
        </div>
        {step === 0 && (
          <div>
            <p className="m-field-label">{t("workspaceLabel")}</p>
            <PlacePicker t={t} places={props.places ?? []} place={place} onPick={setPlace} first />
            <p className="m-field-help">{t("workspaceChoiceHelp")}</p>
            <div className="m-dialog-foot">
              <span>{stepWords(0)}</span>
              <button type="button" className="m-green" disabled={!place} onClick={() => setStep(1)}>{t("next")}</button>
            </div>
          </div>
        )}
        {step === 1 && (
          <form
            onSubmit={(event) => {
              event.preventDefault();
              if (name) setStep(2);
            }}
          >
            <label className="m-field-label" htmlFor="m-channel-name">{t("channelName")}</label>
            <div className={`m-name-field${emptied ? " m-wanting" : ""}`}>
              <span>#</span>
              <input
                id="m-channel-name"
                autoFocus
                value={name}
                placeholder={t("channelNameExample")}
                aria-invalid={emptied || undefined}
                onChange={(event) => (setName(channelName(event.target.value)), setEmptied(!event.target.value), setHinting(true))}
                onKeyDown={(event) => {
                  // Enter takes the prefix the list marks; the button goes on with the name.
                  if (event.key !== "Enter" || event.nativeEvent.isComposing || hints.length === 0) return;
                  event.preventDefault();
                  setName(`${hints[0]!.prefix}-`);
                }}
              />
              <span className="m-name-left">{80 - name.length}</span>
              <PrefixHints hints={hints} onPick={(prefix) => setName(`${prefix}-`)} onClose={() => setHinting(false)} />
            </div>
            {emptied ? <p className="m-field-help m-wanting" role="alert"><I.Warning size={13} /> {t("channelNameWanted")}</p> : <p className="m-field-help">{t("channelNameHelp")}</p>}
            {refusal && <p className="m-start-error">{refusal}</p>}
            <div className="m-dialog-foot">
              <span>{stepWords(1)}</span>
              {several ? (
                <span className="m-dialog-buttons">
                  <button type="button" className="m-plain" onClick={() => setStep(0)}>{t("stepBack")}</button>
                  <button type="submit" className="m-green" disabled={!name}>{t("next")}</button>
                </span>
              ) : (
                <button type="submit" className="m-green" disabled={!name}>{t("next")}</button>
              )}
            </div>
          </form>
        )}
        {step === 2 && (
          <div>
            <p className="m-field-label">{t("visibility")}</p>
            <label className="m-choice">
              <input type="radio" name="visibility" autoFocus={making !== "private"} checked={!isPrivate} disabled={making === "private"} onChange={() => setIsPrivate(false)} />
              <span>{sentencePlaces({ workspace: <b>{workspace}</b> }, (at) => t("publicTo", at))}</span>
            </label>
            <label className="m-choice">
              <input type="radio" name="visibility" checked={isPrivate} onChange={() => setIsPrivate(true)} />
              <span>
                {t("privateTo")}
                <small>{t("privateHelp")}</small>
              </span>
            </label>
            <div className="m-dialog-foot">
              <span>{stepWords(2)}</span>
              <span className="m-dialog-buttons">
                <button type="button" className="m-plain" onClick={() => setStep(1)}>{t("stepBack")}</button>
                <button type="button" className="m-green" disabled={busy} onClick={() => void create()}>{t("create")}</button>
              </span>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
