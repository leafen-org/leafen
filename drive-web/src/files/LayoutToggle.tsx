// The list or grid toggle, as the original's: one choice of two, the keyboard
// stopping at the chosen one and the arrows taking the other. On a phone it is
// one button, the other layout's mark, so the head keeps its room for the name.
import type { KeyboardEvent } from "react";
import { t } from "../i18n";
import { Icon } from "../icons";
import { tipWith } from "../shell/Tips";
import { useDrive, usePhone } from "../state";

// Each mark as large as the original's: 14 across over a list (the list's lines drawn 19, the grid's squares 20), 15 on Home's row of
// suggested files (20 and 22).
const choices = [
  { layout: "list", label: "view.list", icon: "list", size: 19, large: 20 },
  { layout: "grid", label: "view.grid", icon: "grid", size: 20, large: 22 },
] as const;

export function LayoutToggle({ large = false }: { large?: boolean }) {
  const { layout, setLayout } = useDrive();
  const phone = usePhone();
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (!["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown"].includes(event.key)) return;
    event.preventDefault();
    event.stopPropagation();
    const next = layout === "list" ? "grid" : "list";
    setLayout(next);
    event.currentTarget.querySelector<HTMLElement>(`[data-layout="${next}"]`)?.focus();
  };
  if (phone) {
    const other = choices.find((choice) => choice.layout !== layout) ?? choices[1];
    return (
      <button className="icon-button layout-switch" aria-label={t(other.label)} data-tip={tipWith(t(other.label), "⌥V L")} onClick={() => setLayout(other.layout)}>
        <Icon name={other.icon} size={large ? other.large : other.size} />
      </button>
    );
  }
  return (
    <div className={`segmented layout-toggle${large ? " large" : ""}`} role="radiogroup" aria-label={t("view.layout")} onKeyDown={onKeyDown}>
      {choices.map((choice) => (
        <button
          key={choice.layout}
          className={`segment${layout === choice.layout ? " on" : ""}`}
          role="radio"
          aria-checked={layout === choice.layout}
          tabIndex={layout === choice.layout ? 0 : -1}
          data-layout={choice.layout}
          aria-label={t(choice.label)}
          data-tip={tipWith(t(choice.label), "⌥V L")}
          onClick={() => setLayout(choice.layout)}
        >
          {layout === choice.layout && <Icon name="check" size={16} />}
          <Icon name={choice.icon} size={large ? choice.large : choice.size} />
        </button>
      ))}
    </div>
  );
}
