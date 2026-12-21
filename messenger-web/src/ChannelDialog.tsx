// Making a channel, as Slack's dialog: its name (lower case and hyphens as
// one types, at most 80), then who sees it, then whom to add — and, for a
// reader in several workspaces of the organization (Slack's Grid), first
// the workspace it is made in.
import { useState } from "react";

import { AddPeople } from "./AddPeople";
import { useChannelMaking } from "./guest";
import { callMethod } from "./api";
import { PrefixHints, prefixHints, usePrefixes } from "./channelPrefixes";
import { whyWords } from "./FailedLine";
import type { Person, ShownMessage } from "./Frame";
import * as I from "./icons";
import { PeoplePicker } from "./PeoplePicker";
import type { Place } from "./sidebar";
import { Avatar } from "./ui";
import type { Words } from "./words";
import { PlaceIcon } from "./WorkspaceMenu";

type Made = { id: string; name: string };

/** Slack's note to the maker of a new members' default channel, theirs
 * alone: never stored, gone on the next load. */
export function defaultChannelNote(t: Words, workspace: string): ShownMessage {
  return { ts: (Date.now() / 1000).toFixed(6), user: "", name: "", text: t("madeDefault", { workspace }), subtype: "ephemeral" };
}

// A name as Slack's dialog makes it while one types.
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
  onMade: (made: Made, madeDefault: boolean) => void;
}) {
  const { t, people, me, onClose, onMade } = props;
  const several = (props.places?.length ?? 0) > 1;
  const [place, setPlace] = useState(() => props.places?.find((one) => one.id === props.place)?.id ?? props.places?.[0]?.id ?? "");
  const chosenPlace = props.places?.find((one) => one.id === place);
  const workspace = several ? (chosenPlace?.name ?? props.workspace) : props.workspace;
  // 0 is the workspace's step, asked only of a reader in several.
  const [step, setStep] = useState<0 | 1 | 2 | 3>(several ? 0 : 1);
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
  const [everyone, setEveryone] = useState(true);
  const [chosen, setChosen] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  // Why adding people was refused, said over the buttons.
  const [refused, setRefused] = useState<string | null>(null);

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
    setMade({ id: answer.channel.id, name: answer.channel.name ?? name });
    setStep(3);
  }

  async function add() {
    if (!made) return;
    setBusy(true);
    let madeDefault = false;
    const others = everyone ? people.filter((person) => person.id !== me).map((person) => person.id) : chosen;
    if (others.length > 0) {
      // Everyone goes in but whoever can't, as Slack's adds the workspace.
      const invited = await callMethod("conversations.invite", { channel: made.id, users: others.join(","), ...(everyone ? { force: "true" } : {}) });
      // Nobody was added: say so here, the channel made but not yet anyone's
      // default.
      if (!invited.ok) {
        setBusy(false);
        setRefused(invited.error);
        return;
      }
    }
    if (everyone) {
      if (!isPrivate) {
        const answer = await callMethod("admin.teams.settings.setDefaultChannels", { channel_ids: made.id });
        madeDefault = answer.ok;
      }
    }
    setBusy(false);
    onMade(made, madeDefault);
  }

  // In an organization of several workspaces, whom to add is Slack's Grid
  // dialog: its people alone, found by name, or skipped for now.
  if (several && step === 3 && made) {
    const done = () => onMade(made, false);
    // Its workspace's people alone (Slack's Grid).
    return <AddPeople t={t} channel={made} people={people} members={[me]} org={chosenPlace?.name ?? props.org} teams={place ? [place] : undefined}
      title={t("addPeopleTo", { channel: made.name })} onSkip={done} onClose={done} onAdded={done} />;
  }
  return (
    <div className="m-modal-back" role="presentation" onClick={onClose}>
      <div className="m-modal m-channel-dialog" role="dialog" aria-label={t("createChannel")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{step === 3 && made ? t("addPeopleTo", { channel: made.name }) : t("createChannel")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}>
            <I.Close size={18} />
          </button>
        </div>
        {step === 0 && (
          <div>
            <p className="m-field-label">{t("workspaceLabel")}</p>
            <PlacePicker t={t} places={props.places ?? []} place={place} onPick={setPlace} />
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
            <div className="m-name-field">
              <span>#</span>
              <input
                id="m-channel-name"
                autoFocus
                value={name}
                placeholder={t("channelNameExample")}
                onChange={(event) => (setName(channelName(event.target.value)), setHinting(true))}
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
            <p className="m-field-help">{t("channelNameHelp")}</p>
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
            <p className="m-dialog-sub"># {name}</p>
            <p className="m-field-label">{t("visibility")}</p>
            <label className="m-choice">
              <input type="radio" name="visibility" checked={!isPrivate} disabled={making === "private"} onChange={() => setIsPrivate(false)} />
              <span>{t("publicTo", { workspace })}</span>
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
        {step === 3 && made && (
          <div>
            <label className="m-choice">
              <input type="radio" name="who" checked={everyone} onChange={() => setEveryone(true)} />
              <span>{t("addEveryone", { workspace, count: people.length })}</span>
            </label>
            <label className="m-choice">
              <input type="radio" name="who" checked={!everyone} onChange={() => setEveryone(false)} />
              <span>{t("addSpecific")}</span>
            </label>
            {!everyone && (
              <PeoplePicker
                t={t}
                label={t("addSpecific")}
                placeholder={t("addPeopleExample")}
                autoFocus
                choices={people.filter((person) => person.id !== me).map((person) => ({ id: person.id, name: person.name, icon: <Avatar name={person.name} size={20} id={person.id} /> }))}
                picked={chosen}
                onPick={setChosen}
              />
            )}
            {refused && (
              <p className="m-field-error" role="alert">
                {t("inviteFailed")} {whyWords(t, refused)}
              </p>
            )}
            <div className="m-dialog-foot">
              <span />
              <span className="m-dialog-buttons">
                <button type="button" className="m-plain" onClick={() => onMade(made, false)}>{t("skip")}</button>
                <button type="button" className="m-green" disabled={busy || (!everyone && chosen.length === 0)} onClick={() => void add()}>{t("add")}</button>
              </span>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}

/** The workspace a channel is made in, as Slack's picker: the chosen one
 * with its icon; open, a search over the reader's workspaces, the chosen
 * one ticked. */
export function PlacePicker({ t, places, place, onPick, placeholder }: { t: Words; places: Place[]; place: string; onPick: (place: string) => void; placeholder?: string }) {
  const [open, setOpen] = useState(false);
  const [typed, setTyped] = useState("");
  const chosen = places.find((one) => one.id === place);
  const shown = places.filter((one) => one.name.toLowerCase().includes(typed.trim().toLowerCase()));
  const icon = (one: Place) => <span className="m-place-chip-icon"><PlaceIcon place={one} /></span>;
  return (
    <div className="m-place-picker">
      {open ? (
        <input
          autoFocus
          className="m-place-picker-box"
          value={typed}
          placeholder={placeholder ?? t("selectAWorkspace")}
          onChange={(event) => setTyped(event.target.value)}
          onBlur={() => window.setTimeout(() => setOpen(false), 150)}
          onKeyDown={(event) => {
            if (event.key === "Escape") setOpen(false);
            if (event.key === "Enter" && shown[0]) (event.preventDefault(), onPick(shown[0].id), setOpen(false));
          }}
        />
      ) : (
        <button type="button" className="m-place-picker-box" aria-haspopup="listbox" onClick={() => (setTyped(""), setOpen(true))}>
          {chosen && icon(chosen)}
          <span>{chosen?.name ?? placeholder ?? t("selectAWorkspace")}</span>
          <I.Caret size={16} />
        </button>
      )}
      {open && (
        <div className="m-place-picker-list" role="listbox">
          {shown.map((one) => (
            <button key={one.id} type="button" role="option" aria-selected={one.id === place} onMouseDown={(event) => event.preventDefault()} onClick={() => (onPick(one.id), setOpen(false))}>
              <span className="m-place-picker-tick">{one.id === place && <I.Check size={14} />}</span>
              {icon(one)}
              <span>{one.name}</span>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
