// Under a box, those typing where it writes, as Slack's says them: one, two,
// or several people — a person the reader hid not among them, never named.
import { useCovered } from "./hidePeople";
import { useTyping } from "./typing";
import type { Words } from "./words";

export function TypingLine(o: { t: Words; place?: string; names: Record<string, string> }) {
  const { t } = o;
  const covered = useCovered();
  const who = useTyping(o.place).filter((id) => !covered(id)).map((id) => o.names[id] ?? id);
  if (who.length === 0) return null;
  return (
    <div className="m-typing-line" aria-live="polite">
      {who.length === 1 ? t("typingOne", { name: who[0]! }) : who.length === 2 ? t("typingTwo", { name: who[0]!, other: who[1]! }) : t("typingMany")}
    </div>
  );
}
