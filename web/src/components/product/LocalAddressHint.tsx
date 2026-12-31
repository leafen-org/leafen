import { useTranslation } from "react-i18next";
import { linkReach } from "@/lib/serverFacts";
import { useServerAdministrator } from "@/lib/serverAdministrator";
import { openServerAdmin } from "@/components/serverAdmin/serverAdminModel";
import { unreachedIsStartAddress, unreachedPublishedAddress } from "@/lib/serverOrigin";
import { onServerComputer, serverComputerContext } from "@/lib/serverComputer";
import type { Session } from "@/types";
import settings from "@/components/WorkspaceSettingsChrome.module.css";
import styles from "./LocalAddressHint.module.css";
import { sentenceGap } from "@/lib/sentenceGap";
import { WarningIcon } from "@/icons/leafen/automationIcons";

/**
 * Where a link or QR for another device is made while the server has only a
 * local address: one line on what can open it, and to the
 * server's administrator, who alone can, the way to the setting that lets
 * other devices; once the server has an outside address, links are made with
 * it and nothing shows — but for a quick tunnel's, which changes each time
 * Leafen starts again: that one says so in the sentence every place showing
 * it says (QuickAddressNote), and to the administrator the way to an address
 * that stays.
 */
export function LocalAddressHint({ session, address, className, onLeave, purpose }: {
  /** The signed-in account, whose being the server's administrator offers the setting; none offers it to no one. */
  session: Session | null;
  address?: string;
  className?: string;
  /** The place the hint is in closes as the setting opens. */
  onLeave?: () => void;
  /**
   * What the link is for when people outside are its whole point: a site
   * published to the web, a form anyone with its link fills, an app that
   * takes people with no account. A server only
   * its computer or its network opens says so as a warning, before and after
   * (2026-12-02: a published notice and three public forms reached no one
   * outside for three days; the one grey line at the share window's foot
   * went unread).
   */
  purpose?: Purpose;
}) {
  const { t } = useTranslation("app");
  // Who opens it, as every app's windows judge it (serverFacts.ts): a public address that doesn't lead to the server
  // (its start settings', a platform having renamed it, or the one chosen, by the server's own check), a quick
  // tunnel's, this computer's or the network's alone.
  const judged = linkReach(address);
  const reach = judged === "loopback" || judged === "home" ? judged : "";
  const quick = judged === "quick";
  const unreached = judged === "unreached";
  const gone = unreachedPublishedAddress();
  const administrator = useServerAdministrator(session, reach !== null);
  if (!judged) return null;
  if (purpose && reach && !unreached) return <OutsideReachWarning purpose={purpose} reach={reach} administrator={administrator} onLeave={onLeave} />;
  // Who can't open it, said to whoever reads it: "this computer" is the server's only to someone on it (2026-12-02:
  // a phone read that only "this computer" opened the link, and people asked whether colleagues could).
  const onServer = onServerComputer();
  const lead = unreached ? t(unreachedIsStartAddress() ? "localReach.unreached" : "localReach.notOpening", { address: gone })
    : quick ? t("common:quickAddressChanges", { context: serverComputerContext() })
    : t(reach === "home" ? "localReach.homeOnly" : onServer ? "localReach.loopbackOnly" : "localReach.loopbackServerOnly");
  return (
    <p className={className} data-local-address-hint={unreached ? "unreached" : reach || "quick"}>
      {lead}
      {administrator ? <>{sentenceGap(lead)}<button type="button" className={styles.turnOn} data-local-address-turn-on
        onClick={() => openRemoteAccess(onLeave)}>
        {t(unreached ? "localReach.fixAddress" : quick ? "localReach.keepAddress" : "localReach.turnOn")}</button></> : null}
    </p>
  );
}

// Remote access is a section of the server management page, which opens at it.
function openRemoteAccess(onLeave?: () => void) {
  onLeave?.();
  openServerAdmin({ section: "server-tunnel" });
}

/**
 * In place of a QR for another device whose address is this computer's alone,
 * which no device could open: that outside access comes first, and the button
 * that goes there — for anyone but the server's administrator, whom to ask.
 */
export function OutsideAccessFirst({ session, onLeave }: { session: Session; onLeave?: () => void }) {
  const { t } = useTranslation("app");
  const administrator = useServerAdministrator(session);
  return (
    <div className={styles.first} data-outside-access-first>
      <p>{t("localReach.devicesFirst")}</p>
      {administrator ? <button type="button" className={settings.primaryButton} data-local-address-turn-on onClick={() => openRemoteAccess(onLeave)}>
        {t("localReach.turnOn")}</button> : <span>{t("localReach.askAdministrator")}</span>}
    </div>
  );
}

type Purpose = "publish" | "form" | "app";

const WARNINGS = {
  publish: { loopback: "localReach.publishLoopback", home: "localReach.publishHome" },
  form: { loopback: "localReach.formLoopback", home: "localReach.formHome" },
  app: { loopback: "localReach.appLoopback", home: "localReach.appHome" },
} as const;

/**
 * A site, a public form or an app for people outside at an address only the server's computer or its
 * network opens: what that means for the people it is for, and the way to
 * outside access — the setting for the administrator, whom to ask for anyone
 * else.
 */
function OutsideReachWarning({ purpose, reach, administrator, onLeave }: {
  purpose: Purpose;
  reach: "loopback" | "home";
  administrator: boolean;
  onLeave?: () => void;
}) {
  const { t } = useTranslation("app");
  const lead = t(WARNINGS[purpose][reach]);
  return (
    <div className={styles.warning} role="note" data-local-address-hint={reach} data-local-address-purpose={purpose}>
      <WarningIcon size="small" className={styles.warningIcon} aria-hidden="true" />
      <p>
        {lead}{sentenceGap(lead)}
        {administrator ? <button type="button" className={styles.turnOn} data-local-address-turn-on onClick={() => openRemoteAccess(onLeave)}>
          {t("localReach.turnOn")}</button> : t("localReach.askAdministrator")}
      </p>
    </div>
  );
}
