// The button beside a view's title that shows and hides the details pane.
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";
import { tipWith } from "./Tips";

export function DetailsButton() {
  const { detailsOpen, setDetailsOpen } = useDrive();
  const label = t(detailsOpen ? "view.hideDetails" : "view.showDetails");
  return (
    <button className={`icon-button details-button${detailsOpen ? " on" : ""}`} aria-label={label} data-tip={tipWith(label, "⌥V D")} onClick={() => setDetailsOpen(!detailsOpen)}>
      <Icon name="info" />
    </button>
  );
}

/** Brings the keyboard to it from the pane it closed, as the original does. */
export const toDetailsButton = () => requestAnimationFrame(() => document.querySelector<HTMLElement>(".details-button")?.focus());
