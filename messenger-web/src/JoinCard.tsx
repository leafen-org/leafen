// A public channel seen from outside: in place of the box, who is in it and
// joining it, as Slack's card.
import { useFrontline } from "./guest";
import * as I from "./icons";
import { JoinSplit } from "./JoinFor";
import { Avatar } from "./ui";
import type { Words } from "./words";

export function JoinCard(props: { t: Words; name: string; outsiders: string[]; names: Record<string, string>; onJoin?: (until?: number) => void }) {
  const { t, names } = props;
  const frontline = useFrontline();
  const who = props.outsiders.map((id) => names[id] || id);
  const listed = who.length > 1 ? `${who.slice(0, -1).join(", ")} ${t("andWord")} ${who[who.length - 1]}` : (who[0] ?? "");
  return (
    <div className="m-join-card">
      <div>
        <div className="m-join-faces">
          {who.slice(0, 2).map((name) => (
            <Avatar key={name} name={name} size={36} />
          ))}
        </div>
        <h3>
          <I.Hash size={16} />
          {t("joinTitle", { channel: props.name })}
        </h3>
        {who.length > 0 && <p>{t("hereNow", { names: listed })}</p>}
      </div>
      {/* A frontline member joins none; an administrator adds them (guest.ts). */}
      {!frontline && <JoinSplit t={t} label={t("joinChannel")} green onJoin={(until) => props.onJoin?.(until)} />}
    </div>
  );
}
