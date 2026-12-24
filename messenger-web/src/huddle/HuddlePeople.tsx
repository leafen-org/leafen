// Who is or was in a huddle, as the Huddles view shows them: their faces on its
// row, a button that opens a window naming them — its conversation's name, how
// long the reader was in it there (when they were), and each person, the reader
// marked as theirs. Pressing one opens their profile.
import { useContext } from "react";

import { Over } from "../Confirm";
import * as I from "../icons";
import { PeopleContext } from "../usePeople";
import { Avatar } from "../ui";
import type { Words } from "../words";
import type { Room } from "./picks";
import { lasted } from "./HuddleBits";
import "./people.css";
import { noted } from "../namesSaid";

/** Those in a huddle now, or once it ended those who were. */
export const peopleOf = (room: Room) => (room.has_ended ? room.participant_history : room.participants);

/** Their faces, three at most, overlapping: the button that names them all. */
export function HuddleFacesButton(props: { t: Words; room: Room; names: Record<string, string>; onOpen: () => void }) {
  const { t, names } = props;
  const label = t("huddlePeopleShow");
  return (
    <button type="button" className="m-huddle-people-faces" aria-label={label} title={label} onClick={props.onOpen}>
      {peopleOf(props.room).slice(0, 3).map((id) => <Avatar key={id} name={names[id] ?? ""} size={24} id={id} />)}
    </button>
  );
}

/** The window naming them. `place` is its conversation as the sentence says
 * it: a channel's name without its mark, or the people of a direct message. */
export function HuddlePeople(props: {
  t: Words;
  room: Room;
  title: string;
  place: string;
  direct: boolean;
  me: string;
  names: Record<string, string>;
  onClose: () => void;
}) {
  const { t, room, me, names } = props;
  const people = useContext(PeopleContext);
  const fill = { place: props.place, duration: lasted(t, room) };
  const said = room.has_ended && room.participant_history.includes(me) ? t(props.direct ? "huddleWasHereWith" : "huddleWasHereIn", fill) : "";
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-huddle-people" role="dialog" aria-label={said || props.title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <div>
            <h2>{props.title}</h2>
            {said && <p>{said}</p>}
          </div>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}>
            <I.Close size={18} />
          </button>
        </div>
        <div className="m-huddle-people-list">
          {peopleOf(room).map((id) => (
            <button key={id} type="button" className="m-member-row" onClick={() => (props.onClose(), people.open?.(id))}>
              <Avatar name={names[id] ?? ""} size={36} id={id} />
              <strong>
                {names[id] ?? ""}
                {id === me && noted("", t("you"))}
              </strong>
            </button>
          ))}
        </div>
      </div>
    </Over>
  );
}
