// The button beside a view's title that shows and hides the details pane, and
// where the keyboard goes as the pane opens and closes: to its title, or the
// tab a key asked for, and back to the list beside it.
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";
import { heldByNone } from "./keyboardPlace";
import { sendList } from "./keys";
import { keyed } from "./Tips";

export function DetailsButton() {
  const { detailsOpen, setDetailsOpen } = useDrive();
  return (
    <button className={`icon-button details-button${detailsOpen ? " on" : ""}`} {...keyed(t(detailsOpen ? "view.hideDetails" : "view.showDetails"), "⌥V D")}
      onClick={() => (setDetailsOpen(!detailsOpen), !detailsOpen && toDetails())}>
      <Icon name="info" />
    </button>
  );
}

const inPane = (selector: string) => document.querySelector<HTMLElement>(`.details ${selector}`);

/** Brings the keyboard to the pane, opened: to its title. */
export const toDetails = () => void window.setTimeout(() => inPane(".details-title")?.focus());

/** The approvals' tab, had the keyboard come to it before they were read. */
let awaiting: HTMLElement | null = null;

/** To the tab shown, as a key asked for it. */
export const toDetailsTab = () => void window.setTimeout(() => {
  const tab = inPane("[role=tab][aria-selected=true]");
  (tab ?? inPane(".details-title"))?.focus();
  awaiting = tab?.dataset.tab === "approvals" ? tab : null;
  toApprovals();
});

/** On from their tab to the approvals themselves, once they are read: to the first thing to press there. */
export const toApprovals = () => {
  const first = awaiting && awaiting === document.activeElement ? inPane(":is(.approval-none, .approvals) button:not([disabled])") : null;
  if (first) (awaiting = null, first.focus());
};

/** Back from the pane closed: to the item the keyboard was on in the list, or, where it was on none, to the button that shows the pane. */
export const fromDetails = () => void requestAnimationFrame(() => {
  if (heldByNone()) sendList("back");
  if (heldByNone()) document.querySelector<HTMLElement>(".details-button")?.focus();
});
