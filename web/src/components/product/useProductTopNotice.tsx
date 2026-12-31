import type { ReactNode } from "react";
import { useBackupNotice } from "@/components/admin/BackupFailureNotice";
import { useSecurityUpdateNotice } from "@/components/admin/SecurityUpdateNotice";
import { UnenforcedPoliciesNotice } from "@/components/admin/UnenforcedPoliciesNotice";
import { useHeldAppWorkNotice } from "@/components/admin/useHeldAppWorkNotice";
import type { AdministratorSettings } from "@/administratorWire.generated";
import type { Session, Workspace } from "@/types";
import { useAddressHandoffNotice } from "./AddressHandoffNotice";
import { useAppUpdateNotice } from "./AppUpdateNotice";
import { useProperAddressOffer } from "./ProperAddressOffer";
import { usePeopleRuleWaitsNotice } from "./usePeopleRuleWaitsNotice";
import { useSteadyBand } from "@/components/shell/useSteadyBand";
import { useAppFullWindow } from "@/lib/appFullWindow";
import { serverOnThisComputer } from "@/lib/deviceFolder";

/**
 * The one band over the app. A server whose data moved elsewhere comes
 * first; then a sign-in just carried over from the server's earlier address,
 * which says so once and offers what that address held (2026-11-07: a
 * standing band, such as backups being off, kept it from showing at all);
 * then what the apps do on their own on hold after a restore, which waits
 * for one answer and is gone with it;
 * organization policies the server doesn't enforce come before a security
 * release, and that before a failing backup. A security release found by the
 * desktop app's own server is the app's band to say, as only updating the
 * app updates that server (the server's band there, whose button only
 * opened the version settings, hid the app's "restart to apply"); a server
 * elsewhere keeps its own band for its administrators. What a workspace's
 * owner is asked to choose comes after the backups. A restored version
 * says so in its page (PageRestoredNotice). An app's full window keeps only its own bar:
 * advice waits until it gives the window back, and only a band saying
 * changes aren't kept stays over it.
 */
export function useProductTopNotice({ session, administratorSettings, administratorKnown, openServerData, pathname, serverMovedNotice, workspace }: {
  session: Session;
  workspace: Workspace | null;
  administratorSettings: AdministratorSettings | null;
  /** Whether the server has said if the account administers it. */
  administratorKnown: boolean;
  openServerData: (section?: "data" | "standby" | "updates" | "restore") => void;
  pathname: string;
  serverMovedNotice: ReactNode;
}): ReactNode {
  const backupNotice = useBackupNotice(session, administratorSettings !== null, openServerData, administratorKnown);
  const openUpdates = () => openServerData("updates");
  const ownServer = serverOnThisComputer();
  const updates = administratorSettings?.updates;
  const securityNotice = useSecurityUpdateNotice(ownServer ? null : administratorSettings, openUpdates);
  const appUpdate = useAppUpdateNotice(ownServer && updates?.newer && updates.security && updates.latestVersion
    ? { version: updates.latestVersion } : null, openUpdates, session);
  const handoffNotice = useAddressHandoffNotice(session);
  const properAddressOffer = useProperAddressOffer(session);
  const heldAppWork = useHeldAppWorkNotice(session, administratorSettings !== null);
  const peopleWaits = usePeopleRuleWaitsNotice(session, workspace);
  // What only advises comes in and goes with a page (useSteadyBand); what
  // says changes aren't kept comes at once.
  const advice = useSteadyBand(handoffNotice ?? heldAppWork ?? (administratorSettings?.unenforcedOrganizationPolicies?.length
    ? <UnenforcedPoliciesNotice policies={administratorSettings.unenforcedOrganizationPolicies} />
    : securityNotice ?? (appUpdate.urgent ? appUpdate.notice : null) ?? backupNotice ?? peopleWaits ?? properAddressOffer ?? appUpdate.notice), pathname);
  const fullWindow = useAppFullWindow();
  return serverMovedNotice ?? (fullWindow ? null : advice);
}
