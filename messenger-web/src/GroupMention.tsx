// A user group's name in a message, as Slack's: its handle as a chip —
// highlighted for those in it — that opens the group beside.
import { broadcast } from "./liveBus";
import { handleOf, inGroup, useUsergroups } from "./usergroups";

export function GroupMention({ id, kept, me }: { id: string; kept?: string; me: string }) {
  useUsergroups();
  return (
    <button
      type="button"
      className={`m-mention m-mention-button${inGroup(id, me) ? " m-mention-me" : ""}`}
      onClick={(event) => {
        event.stopPropagation();
        broadcast({ type: "open_usergroup", usergroup: id });
      }}
    >
      @{handleOf(id, kept)}
    </button>
  );
}
