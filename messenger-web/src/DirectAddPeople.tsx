// Adding people to a direct message or a group one, in two windows: "이 대화에
// 사용자 추가" — whom, as chips in its field, those who match listed over the
// window as one types (a direct message holds nine with the reader) — then
// "대화 내역을 포함하시겠습니까?" (DirectHistory.tsx). Done, the group of them
// all opens with the history chosen moved into it.
import { useState, type KeyboardEvent } from "react";

import { acted } from "./act";
import { Over } from "./Confirm";
import { DirectHistory } from "./DirectHistory";
import { useChipPick } from "./chipPick";
import * as I from "./icons";
import { calledBy } from "./peopleNames";
import { Avatar } from "./ui";
import type { Words } from "./words";

// The people a direct message may hold besides the reader: nine with them.
const MOST = 8;

export function DirectAddPeople(props: {
  t: Words;
  language: string;
  // The conversation, and who is in it (the reader too).
  id: string;
  members: string[];
  people: { id: string; name: string }[];
  names: Record<string, string>;
  me: string;
  onClose: () => void;
  // The group they were added into, to open once the sidebar has it.
  onAdded: (group: string) => void;
}) {
  const { t } = props;
  const [chosen, setChosen] = useState<{ id: string; name: string }[]>([]);
  const [query, setQuery] = useState("");
  // Who matches is listed as one types, until Esc puts the list away.
  const [shut, setShut] = useState(false);
  const [step, setStep] = useState<1 | 2>(1);
  const [going, setGoing] = useState(false);
  const wanted = query.trim().toLowerCase();
  const room = MOST - (props.members.length - 1) - chosen.length;
  const found = wanted
    ? props.people.filter((person) => !props.members.includes(person.id) && !chosen.some((one) => one.id === person.id) && calledBy(person, wanted)).slice(0, 20)
    : [];
  const take = (person: { id: string; name: string }) => {
    if (room <= 0) return;
    setChosen((now) => [...now, person]);
    setQuery("");
  };
  const chips = useChipPick(chosen.length, (at) => setChosen((now) => now.filter((_, other) => other !== at)));
  // Enter takes who matches first; the chips by their keys.
  const onKey = (event: KeyboardEvent<HTMLInputElement>) => {
    if (chips.keys(event) || event.nativeEvent.isComposing) return;
    if (event.key === "Enter" && found[0]) {
      event.preventDefault();
      take(found[0]);
    } else if (event.key === "Escape" && wanted && !shut) {
      event.preventDefault();
      setShut(true);
    }
  };
  // The server moves the history: what moved can't be put back, so it is
  // the one to say it was done.
  async function done(history: string) {
    setGoing(true);
    const answer = await acted("conversations.addToDirect", { channel: props.id, users: chosen.map((one) => one.id).join(","), history });
    setGoing(false);
    if (answer.ok) props.onAdded(answer.channel.id);
  }
  if (step === 2) {
    return (
      <DirectHistory t={t} language={props.language} id={props.id} added={chosen.map((one) => one.name)} names={props.names} me={props.me} going={going}
        onBack={() => setStep(1)} onClose={props.onClose} onDone={(history) => void done(history)} />
    );
  }
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-edit-dialog m-direct-add" role="dialog" aria-label={t("dmAddPeople")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("dmAddPeople")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}>
            <I.Close size={18} />
          </button>
        </div>
        <div className="m-add-field">
          <div className="m-name-field m-chip-field">
            {chosen.map((one, index) => (
              <span key={one.id} className="m-chip" {...chips.chip(index)}>
                <Avatar name={one.name} size={20} id={one.id} />
                {one.name}
                <button type="button" aria-label={t("close")} onClick={() => setChosen((now) => now.filter((other) => other.id !== one.id))}>
                  <I.Close size={14} />
                </button>
              </span>
            ))}
            <input autoFocus value={query} placeholder={chosen.length === 0 ? t("dmAddExample") : ""} onChange={(event) => (setQuery(event.target.value), setShut(false))} {...chips.words} onKeyDown={onKey} />
          </div>
          {wanted && !shut && (
            <div className="m-add-found" role="listbox" aria-label={t("suggestions")} onMouseDown={(event) => event.preventDefault()}>
              {found.map((person, at) => (
                <button key={person.id} type="button" role="option" aria-selected={at === 0} onClick={() => take(person)}>
                  <Avatar name={person.name} size={20} id={person.id} />
                  <strong>{person.name}</strong>
                  {at === 0 && <kbd>Enter</kbd>}
                </button>
              ))}
              {found.length === 0 && <p>{t("searchNoOffer")}</p>}
            </div>
          )}
        </div>
        <p className="m-direct-limit">{t("dmAddLimit")}</p>
        <div className="m-modal-buttons">
          <button type="button" className="m-green" disabled={chosen.length === 0} onClick={() => setStep(2)}>{t("next")}</button>
        </div>
      </div>
    </Over>
  );
}
