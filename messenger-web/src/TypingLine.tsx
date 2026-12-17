// Under a box, those typing where it writes, as Slack's says them: one, two,
// or several people.
import { useTyping } from "./typing";
import type { Words } from "./words";

export function TypingLine(o: { t: Words; place?: string; names: Record<string, string> }) {
  const { t } = o;
  const who = useTyping(o.place).map((id) => o.names[id] ?? id);
  if (who.length === 0) return null;
  return (
    <div className="m-typing-line" aria-live="polite">
      {who.length === 1 ? t("typingOne", { name: who[0]! }) : who.length === 2 ? t("typingTwo", { name: who[0]!, other: who[1]! }) : t("typingMany")}
    </div>
  );
}
