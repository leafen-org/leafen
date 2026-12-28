// A key in its box, as a window of keyboard shortcuts lists them: an arrow or
// Shift's mark is drawn, any other key's name written. A typeface that lines
// up letters has those marks at any size, some half of others'. The one drawn
// is still read, copied and found as the letter it is. How the box itself
// looks is the window's own.
import "./keyCap.css";

/** An arrow, 8.4 long and 7.6 across its head, pointed down. */
const arrow = "M7 3.35v7.3M3.75 7.4 7 10.65 10.25 7.4";
/** The marks drawn. Shift's is 12 high. */
const marks: Record<string, { path: string; turn?: number }> = {
  "⇧": { path: "M7 1.6 12.4 7.4H9.6v5H4.4v-5H1.6Z" },
  "↓": { path: arrow }, "←": { path: arrow, turn: 90 }, "↑": { path: arrow, turn: 180 }, "→": { path: arrow, turn: 270 },
};

/** `className` is the box's own, where the window draws it by one. */
export function KeyCap({ name, className }: { name: string; className?: string }) {
  const mark = marks[name];
  if (!mark) return <kbd className={className ?? "leafen-key-cap"}>{name}</kbd>;
  return (
    <kbd className={className ? `leafen-key-cap ${className}` : "leafen-key-cap"}>
      <span className="leafen-key-letter">{name}</span>
      <svg width={14} height={14} viewBox="0 0 14 14" fill="none" stroke="currentColor" strokeWidth={1.1} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
        <path d={mark.path} transform={mark.turn ? `rotate(${mark.turn} 7 7)` : undefined} />
      </svg>
    </kbd>
  );
}
