import { useTranslation } from "react-i18next";
import { listed } from "@/lib/sentenceGap";
import { guestAlsoText } from "./guestAlsoText";
import { readsText } from "./PlatformAppAsks";
import type { PlatformGuestsLine } from "./platformAppsApi";
import type { PlatformAskedLine } from "./platformAskedApi";
import reviewStyles from "./AppPackageReviewDialog.module.css";

/**
 * The review's box of people without an account, and what it says beside it: for an app that
 * gives them something to do, what anyone with its address may and what only
 * who has a link may; for one they only play in, that they come into its
 * rooms. With each, what leaving the box as it is does to those let in now,
 * and, of an app that reads what is in Leafen, that they may be shown it.
 */
export function PlatformReviewGuests({ line, also, reads, checked, disabled, onChange }: {
  line: PlatformGuestsLine;
  /** What else letting them in opens to them. */
  also: readonly PlatformAskedLine[];
  /** What the app reads of Leafen's. */
  reads: readonly string[];
  checked: boolean;
  disabled: boolean;
  onChange: (on: boolean) => void;
}) {
  const { t } = useTranslation("serverConsole");
  const { acts = [], yes, no, on, ticked, blocked } = line, address = yes === "address";
  const named = (which: typeof acts) => listed(which.map((each) => each.name));
  const said: string[] = [];
  if (acts.length) {
    const anyone = named(acts.filter((each) => address && each.address)), linked = named(acts.filter((each) => !address || !each.address));
    if (anyone) said.push(t("apps.platform.reviewActsAddress", { names: anyone }));
    if (linked) said.push(t(address ? "apps.platform.reviewActsLink" : "apps.platform.reviewActsLinked", { names: linked }));
  } else if (address) said.push(t("apps.platform.guestAddressNote"));
  const more = guestAlsoText(also, t);
  if (more) said.push(more);
  if (no === "on") said.push(t(acts.length ? "apps.platform.reviewActsLeft" : "apps.platform.guestAddressLeft"));
  else if (on && !ticked) said.push(t(acts.length ? "apps.platform.reviewActsAgain" : "apps.platform.guestLinksAgain"));
  else if (!acts.length && !address) said.push(t("apps.platform.guestLinksNote"));
  return (
    <label className={reviewStyles.guestLinks} data-platform-app-review-guests={yes}>
      <input type="checkbox" checked={checked} disabled={disabled} onChange={(event) => onChange(event.target.checked)} />
      <span>
        <strong>{t(acts.length ? "apps.platform.reviewActsAllow" : address ? "apps.platform.guestAddressAllow" : "apps.platform.guestLinksAllow")}</strong>
        {said.map((each) => <span key={each}>{each}</span>)}
        {reads.length ? <span data-platform-app-review-guests-data>{t("apps.platform.guestsHearData", { names: listed(reads.map((what) => readsText(what, t))) })}</span> : null}
        {blocked ? <span data-platform-app-review-guests-blocked>{t("apps.platform.guestLinksBlocked")}</span> : null}
      </span>
    </label>
  );
}
