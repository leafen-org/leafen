// The labels a file carries as they show beside its name: the first one's
// badge, or its name on a plain chip, and how many more there are. Pointing
// at them shows them all; a press opens them in the file's details.
import { useMemo, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import type { DriveFile } from "../api";
import { t } from "../i18n";
import { useDrive } from "../state";
import { showLabelSection, shownOf, useLabels, wordOf, type Color, type Shown } from "./labelsApi";
import "./labels.css";

/** A colour of a badge as CSS, and whether dark words read on it. */
export function paintOf(color: Color): { background: string; light: boolean } {
  const [red, green, blue] = [color.red ?? 0, color.green ?? 0, color.blue ?? 0];
  const parts = [red, green, blue].map((part) => Math.round(part * 255)).join(" ");
  return { background: `rgb(${parts})`, light: 0.299 * red + 0.587 * green + 0.114 * blue > 0.6 }; // check-colors: data — the colour the administrator gave
}

/** A name on its badge's colour, or on a plain chip where it has none. */
export function Badge({ name, color }: { name: string; color?: Color }) {
  const paint = color && paintOf(color);
  return (
    <span className={`label-badge${paint ? (paint.light ? " light-ground" : "") : " plain"}`} style={paint ? { background: paint.background } : undefined}>
      {name}
    </span>
  );
}

const ShownBadge = ({ one }: { one: Shown }) => <Badge name={wordOf(one)} color={one.choice?.properties.badgeConfig?.color} />;

/** Beside a name: a file's first label and the count of the others; in words, "and 2 more", at the head of its details and its preview. */
export function FileLabels({ file, words = false, onPress, children }: { file: DriveFile; words?: boolean; onPress?: (first: boolean) => void; children?: ReactNode }) {
  const all = useLabels();
  const shown = shownOf(file.labelInfo?.labels, all);
  return shown.length ? (
    <Chips id={file.id} shown={shown} words={words} onPress={onPress}>
      {children}
    </Chips>
  ) : null;
}

/** Whether any of these files shows a label. */
export function useLabelled(files: DriveFile[]): boolean {
  const all = useLabels();
  return useMemo(() => files.some((file) => shownOf(file.labelInfo?.labels, all).length > 0), [files, all]);
}

function Chips({ id, shown, words, onPress, children }: { id: string; shown: Shown[]; words: boolean; onPress?: (first: boolean) => void; children?: ReactNode }) {
  const { setDetailsOpen, setDetailsTab } = useDrive();
  const box = useRef<HTMLSpanElement>(null);
  const wait = useRef(0);
  const [bubble, setBubble] = useState<{ x: number; y: number } | null>(null);
  const leave = () => (window.clearTimeout(wait.current), setBubble(null));
  // The press goes on to the row, which picks the file.
  const press = (first: boolean) => {
    leave();
    if (onPress) return onPress(first);
    setDetailsTab("details");
    setDetailsOpen(true);
    showLabelSection(id);
  };
  return (
    <span
      className="label-chips"
      ref={box}
      onMouseEnter={() => {
        wait.current = window.setTimeout(() => {
          const at = box.current?.getBoundingClientRect();
          if (at) setBubble({ x: at.left + at.width / 2, y: at.top });
        }, 300);
      }}
      onMouseLeave={leave}
    >
      <button type="button" className="label-chip" tabIndex={words ? 0 : -1} aria-label={t("labels.open", { name: wordOf(shown[0]) })} onClick={() => press(true)}>
        <ShownBadge one={shown[0]} />
      </button>
      {shown.length > 1 && (
        <button type="button" className="label-chip" tabIndex={words ? 0 : -1} aria-label={t("labels.more", { count: shown.length - 1 })} onClick={() => press(false)}>
          <Badge name={words ? t("labels.more", { count: shown.length - 1 }) : `+${shown.length - 1}`} />
        </button>
      )}
      {children}
      {bubble &&
        !onPress &&
        createPortal(
          <span className="label-bubble" style={{ left: bubble.x, top: bubble.y }} aria-hidden>
            {shown.map((one) => (
              <ShownBadge key={one.label.id} one={one} />
            ))}
          </span>,
          document.body,
        )}
    </span>
  );
}
