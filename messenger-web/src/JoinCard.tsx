// A public channel seen from outside: in place of the box, its own or a
// thread's (reply), who is in it and joining it.
import { useFrontline } from "./guest";
import * as I from "./icons";
import { JoinSplit } from "./JoinFor";
import { Avatar } from "./ui";
import type { Words } from "./words";
import { namesTogether } from "./namesSaid";

export function JoinCard(props: { t: Words; name: string; outsiders: string[]; agent?: string; reply?: boolean; names: Record<string, string>; onJoin?: (until?: number) => void }) {
  const { t, names } = props;
  const frontline = useFrontline();
  const who = props.outsiders.map((id) => names[id] || id);
  // An agent's code channel shows its people's faces; its agent, named with them, has its own in the message list.
  const faces = props.outsiders.filter((id) => id !== props.agent);
  return (
    <div className="m-join-card">
      <div>
        <div className="m-join-faces">
          {faces.slice(0, 2).map((id) => (
            <Avatar key={id} id={id} name={names[id] || id} size={36} />
          ))}
        </div>
        <h3>
          <I.Hash size={16} />
          {t(props.reply ? "joinToReply" : "joinTitle", { channel: props.name })}
        </h3>
        {who.length > 0 && <p>{t("hereNow", { count: who.length, names: namesTogether(who) })}</p>}
      </div>
      {/* A frontline member joins none; an administrator adds them (guest.ts). */}
      {!frontline && <JoinSplit t={t} label={t("joinChannel")} green onJoin={(until) => props.onJoin?.(until)} />}
    </div>
  );
}
