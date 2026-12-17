import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { serverComputerContext } from "@/lib/serverComputer";
import { TunnelFailureDetails } from "./TunnelFailureDetails";
import { tunnelFailureLine } from "./tunnelFailureLine";
import styles from "./RemoteAddressChoice.module.css";
import own from "./RemoteAddressDomainStep.module.css";

/**
 * The address step's own domain (RemoteAddressChoice): its https address,
 * and, folded under it, the token of a Cloudflare tunnel of one's own that
 * brings the address here — the way "내 도메인 사용" names among its three,
 * which Settings › Server › Access from outside offers as its own choice
 * (2026-12-02: the first setup had only the address, and a tunnel's token
 * went in by an agent alone). With a token Leafen runs that tunnel itself;
 * without one the address is served by the person's own proxy or port
 * forwarding.
 */
export function RemoteAddressDomainForm({ domain, token, door, busy, error, onDomain, onToken, onApply, onBack }: {
  domain: string;
  token: string;
  /** Where the tunnel's route sends requests on this server (its door), once the server says it. */
  door?: string;
  busy: boolean;
  error: string;
  onDomain(value: string): void;
  onToken(value: string): void;
  onApply(): void;
  onBack(): void;
}) {
  const { t } = useTranslation(["serverConsole", "common"]);
  return (
    <form className={styles.progress} data-remote-domain onSubmit={(event) => { event.preventDefault(); onApply(); }}>
      <p>{t("serverConsole:remoteChoice.domainDescription")}</p>
      <label className={styles.field}>
        <span>{t("serverConsole:tunnel.addressField")}</span>
        <input type="url" value={domain} disabled={busy} placeholder="https://wiki.example.com" required data-remote-domain-field
          onChange={(event) => onDomain(event.target.value)}
          {...(error ? { "aria-invalid": true as const, "aria-describedby": "remote-address-error" } : {})} />
      </label>
      <p className={styles.fact}>{t("serverConsole:tunnel.ownAddressFact")}</p>
      {/* Open while a token is in it, so one put in before going back is seen again. */}
      <details className={`${styles.more} ${own.fold}`} data-remote-domain-tunnel open={token ? true : undefined}>
        <summary className={own.foldSummary}>{t("serverConsole:remoteChoice.tunnelToken")}</summary>
        <p className={styles.fact}>{t("serverConsole:remoteChoice.tunnelTokenBody", { context: serverComputerContext() })}</p>
        <label className={styles.field}>
          <span>{t("serverConsole:tunnel.tokenField")}</span>
          <input type="password" autoComplete="off" value={token} disabled={busy} placeholder={t("serverConsole:tunnel.tokenPlaceholder")}
            data-remote-domain-token onChange={(event) => onToken(event.target.value)} />
        </label>
        {door ? <p className={styles.fact} data-remote-domain-door>{t("serverConsole:tunnel.door", { address: door })}</p> : null}
      </details>
      <div className={styles.handoff}>
        {/* Empty, the field's own refusal says what is missing (the setup forms' rule), not a silent button. */}
        <button type="submit" className={styles.openButton} disabled={busy} data-remote-domain-apply>
          {t("serverConsole:tunnel.turnOn")}
        </button>
        <button type="button" className={styles.laterLink} disabled={busy} onClick={onBack}>{t("common:actions.back")}</button>
      </div>
    </form>
  );
}

/**
 * While the own domain is checked, or the tunnel of one's own connects and
 * then is checked: what it waits on, why it hasn't opened yet in the
 * screen's words (the tunnel's own folded), and the way back.
 */
export function RemoteAddressDomainWait({ address, tunnel, failure, failureKind, bar, children }: {
  address: string;
  /** The tunnel of one's own, not yet connected; otherwise the address is being checked. */
  tunnel: boolean;
  failure?: string;
  failureKind?: string;
  /** The step's moving bar, labelled with the line. */
  bar(label: string): ReactNode;
  /** The way back and "나중에". */
  children: ReactNode;
}) {
  const { t } = useTranslation("serverConsole");
  const line = t(tunnel ? "remoteChoice.tunnelStarting" : "remoteChoice.domainChecking", { address });
  return (
    <div className={styles.progress} role="status" data-remote-domain-check={tunnel ? "tunnel" : "address"}>
      <p>{line}</p>
      {bar(line)}
      {tunnel && failure ? <><p className={styles.note} data-remote-own-tunnel-failing={failureKind || "unknown"}>
        {tunnelFailureLine(t, failureKind)}</p><TunnelFailureDetails failure={failure} /></> : null}
      {children}
    </div>
  );
}
