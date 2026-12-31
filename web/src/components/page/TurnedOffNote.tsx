import { Fragment } from "react";
import { useTranslation } from "react-i18next";
import { requestSettingsWindow } from "@/components/settings/settingsWindowRequest";
import { pushRoute } from "@/lib/router";
import { joinSentences } from "@/lib/sentenceGap";
import type { PublicMutationTurnedOff, PublicMutationTurnedOffBy, PublicMutationTurnedOffWhat } from "@/publicMutationWire.generated";
import styles from "./TurnedOffNote.module.css";

// Whose switch it is, by what it keeps off: the organization's, unless only a teamspace's does.
const SAID: Record<PublicMutationTurnedOffWhat, { organization: string; teamspace: string; both: string }> = {
  publishing: { organization: "publishingTurnedOff", teamspace: "publishingTurnedOffTeamspace", both: "publishingTurnedOffBoth" },
  guests: { organization: "guestsTurnedOff", teamspace: "guestsTurnedOffTeamspace", both: "guestsTurnedOffBoth" },
  external_email: { organization: "externalEmailTurnedOff", teamspace: "guestsTurnedOffTeamspace", both: "externalEmailTurnedOff" },
};
const OPEN: Record<PublicMutationTurnedOffBy, string> = {
  security: "turnedOffOpenSecurity", loss_prevention: "turnedOffOpenLossPrevention", teamspace: "turnedOffOpenTeamspace",
};
// The row of 보안 each is, and of data loss prevention, with the tab that draws it: the settings open with it lit.
const SECURITY_ROW: Record<PublicMutationTurnedOffWhat, string[]> = {
  publishing: ["disablePublicSharing", "securityTabGeneral"], guests: ["guestAccessRow", "membersGuestsTitle"],
  external_email: ["externalEmailSharingRow", "membersGuestsTitle"],
};
const LOSS_PREVENTION_ROW: Record<PublicMutationTurnedOffWhat, string> = {
  publishing: "enterprise_blockPublicSharing", guests: "enterpriseEnableDlp", external_email: "enterprise_blockExternalSharing",
};

/** Whose switch keeps this off, in a sentence. */
export function useTurnedOffSaid() {
  const { t } = useTranslation("topBar");
  return (what: PublicMutationTurnedOffWhat, off: readonly PublicMutationTurnedOff[]) => {
    const teamspace = off.some((one) => one.by === "teamspace"), organization = off.some((one) => one.by !== "teamspace");
    return t(SAID[what][teamspace && organization ? "both" : teamspace ? "teamspace" : "organization"]);
  };
}

/** Opens the switch that keeps this off, where the reader changes it: the settings at its row, or the teamspace's own over the page. */
export function useOpenTurnedOff() {
  const { t } = useTranslation("workspaceSettingsDialog");
  return ({ what, by, teamspaceId }: PublicMutationTurnedOff) => {
    if (by === "teamspace") {
      const address = new URL(window.location.href);
      address.searchParams.set("teamspace-settings", teamspaceId ?? "");
      address.searchParams.set("teamspace-tab", "security");
      pushRoute(`${address.pathname}${address.search}${address.hash}`);
    } else if (by === "loss_prevention") {
      requestSettingsWindow({ section: "enterprise", lit: [t(LOSS_PREVENTION_ROW[what]), t("enterpriseEnableDlp")] });
    } else {
      requestSettingsWindow({ section: "sharing-security", lit: SECURITY_ROW[what].map((key) => t(key)) });
    }
  };
}

/**
 * What the organization or the page's teamspace keeps off here, by whose
 * switch, and what that shuts now (`shut`); whoever changes the switch has a
 * button to it. `onOpen` puts away the window the note is in first.
 */
export function TurnedOffNote({ what, off, shut, onOpen, className, ...rest }: {
  what: PublicMutationTurnedOffWhat; off: readonly PublicMutationTurnedOff[]; shut?: string; onOpen?(): void; className?: string;
} & { [data: `data-${string}`]: string | boolean | undefined; role?: string }) {
  const { t } = useTranslation("topBar");
  const said = useTurnedOffSaid(), open = useOpenTurnedOff();
  return (
    <p className={className} {...rest}>
      {joinSentences([said(what, off), shut ?? ""].filter(Boolean))}
      {off.filter((one) => one.canChange).map((one) => <Fragment key={one.by}>
        {" "}
        <button type="button" className={styles.open} data-turned-off-open={one.by} onClick={() => { onOpen?.(); open(one); }}>{t(OPEN[one.by])}</button>
      </Fragment>)}
    </p>
  );
}
