// A field of the advanced search that opens its choices under it, as the
// original's list boxes: as wide as the field, the one picked marked by its
// row, the field's triangle turned up while they are open.
import { useId, useState, type ReactElement } from "react";
import { Icon } from "../icons";
import { Menu, type MenuItem } from "../Menu";

export type Choice = { value: string; label: string; icon?: ReactElement; onSelect?: () => void };

export function AdvancedPick({ label, value, choices, onChange, shown, shownIcon }: {
  label: string; value: string; choices: Choice[]; onChange?: (value: string) => void;
  /** What the field says when what is picked is none of its choices, as a folder picked from its own dialog. */
  shown?: string; shownIcon?: ReactElement;
}) {
  const [at, setAt] = useState<{ x: number; y: number; width: number } | null>(null);
  // A press on the field closes what it opened, not the menu first and the field opening it again.
  const id = useId();
  const picked = choices.find((choice) => choice.value === value);
  const items: MenuItem[] = choices.map((choice) => ({
    label: choice.label,
    icon: choice.icon,
    selected: choice.value === value,
    onSelect: choice.onSelect ?? (() => onChange?.(choice.value)),
  }));
  return (
    <>
      <button
        type="button"
        data-pick={id}
        className={`text-field advanced-pick advanced-menu${at ? " open" : ""}`}
        aria-haspopup="menu"
        aria-expanded={at !== null}
        aria-label={`${label}: ${picked?.label ?? shown ?? ""}`}
        onClick={(event) => {
          const box = event.currentTarget.getBoundingClientRect();
          setAt(at ? null : { x: box.left, y: box.bottom, width: box.width });
        }}
      >
        {picked ? picked.icon : shownIcon}
        <span className="grow file-name">{picked?.label ?? shown}</span>
        {/* The original's triangle: 10 by 5, as the 24 one draws it. */}
        <Icon name="drop" size={24} />
      </button>
      {/* The list as wide as its field, as the original's: 256 where the field is, the field's width where a phone stretches it. */}
      {at && (
        <span className="advanced-list-width" style={{ ["--pick-width" as string]: `${at.width}px` }}>
          <Menu className="advanced-list" label={label} items={items} x={at.x} y={at.y} keep={`[data-pick="${id}"]`} onClose={() => setAt(null)} />
        </span>
      )}
    </>
  );
}
