// A person named in a message or a canvas, as Slack's: their name as a
// chip — highlighted when it is the reader — that opens their profile card
// at it when pressed, by the pointer or the keyboard. One the reader doesn't
// see — a guest sees only the people of their conversations — reads as
// Slack's private user, never by their ID, and opens nothing.
import { useContext } from "react";

import { useSignedInID } from "./kept";
import { broadcast } from "./liveBus";
import { PeopleContext } from "./usePeople";
import { words } from "./words";

/** What a person the reader doesn't see is called where they are named, as
 * Slack's mention of one reads. */
export const unseenName = () => words()("privateUserInfo");

/** Whether a person named by their ID alone is one the reader doesn't see:
 * their name isn't known once the workspace's people are. */
export function useUnseen(id: string, name: string): boolean {
  const { users } = useContext(PeopleContext);
  const me = useSignedInID();
  return name === id && users[me] !== undefined && users[id] === undefined;
}

export function UserMention({ id, name, me }: { id: string; name: string; me: string }) {
  if (useUnseen(id, name)) return <span className="m-mention">@{unseenName()}</span>;
  return (
    <button
      type="button"
      data-person={id}
      className={`m-mention m-mention-button${id === me ? " m-mention-me" : ""}`}
      onClick={(event) => {
        event.stopPropagation();
        broadcast({ type: "open_card", user: id, anchor: event.currentTarget.getBoundingClientRect() });
      }}
    >
      @{name}
    </button>
  );
}
