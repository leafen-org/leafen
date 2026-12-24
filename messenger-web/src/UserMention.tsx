// A person named in a message or a canvas: their name as a chip — highlighted
// when it is the reader — that opens their profile card at it when pressed, by
// the pointer or the keyboard. One the reader doesn't see — a guest sees only
// the people of their conversations — reads as a private user, never by their
// ID, and opens nothing.
import { useContext, useEffect } from "react";

import { useSignedInID } from "./kept";
import { broadcast } from "./liveBus";
import { PeopleContext } from "./usePeople";
import { words } from "./words";

/** What a person the reader doesn't see is called where they are named. */
export const unseenName = () => words()("privateUserInfo");

/** Whether a person named by their ID alone is one the reader doesn't see:
 * their name isn't known once the workspace's people are. One not among them
 * is asked of once (usePeople), as someone whose invitation was taken back
 * is no longer among them and stays named, as a deactivated person is (a revoked invitation leaves
 * its member deactivated): only one the server doesn't give the reader stays unseen. */
export function useUnseen(id: string, name: string): boolean {
  const { users } = useContext(PeopleContext);
  const me = useSignedInID();
  const unseen = name === id && users[me] !== undefined && users[id] === undefined;
  useEffect(() => {
    if (unseen) broadcast({ type: "meet_people", users: [id] });
  }, [unseen, id]);
  return unseen;
}

export function UserMention({ id, name, me }: { id: string; name: string; me: string }) {
  if (useUnseen(id, name)) return <span dir="auto" className="m-mention">@{unseenName()}</span>;
  return (
    <button
      type="button" dir="auto"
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
