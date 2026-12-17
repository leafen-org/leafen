import { useTranslation } from "react-i18next";
import { AppSelect } from "@/components/AppSelect";
import styles from "./AdministratorSettingsPage.module.css";
import dataStyles from "./AdministratorDataManagement.module.css";
import { SettingRow } from "./AdministratorSettingRows";
import { AddressCertificateHandOff } from "./AddressCertificateHandOff";
import type { Session } from "@/types";
import { serverComputerContext } from "@/lib/serverComputer";

/** How HTTPS comes at your own address: your proxy, the certificate Leafen gets itself, or your own files. */
export type AddressCertificate = "proxy" | "automatic" | "own";

/** What the server says of your own address's certificate (GET /admin/tunnel). */
export type AddressCertificateStatus = {
  mode: string;
  addressCertificate?: "automatic" | "own";
  /** The authority the certificate comes from: Let's Encrypt, or another the server is set to. */
  addressIssuer?: string;
  /** The port of this computer outside port 443 is sent to (in a container, the one its host publishes). */
  addressForwardPort?: number;
  addressTlsPort?: number;
  /** A port the address needed that another program holds; its name and pid, "" when it can't be read. */
  addressPortHeld?: { port: number; program: string };
  stage?: string;
};

/** The certificate the address is served with now, as the choice starts from it. */
export function addressCertificateOf(status: AddressCertificateStatus | null): AddressCertificate {
  if (status?.mode !== "address") return "proxy";
  return status.addressCertificate ?? "proxy";
}

/**
 * "HTTPS" under "내 도메인 사용": whether the administrator's own proxy takes
 * HTTPS at the address (Leafen takes no port), or Leafen gets the address's
 * certificate itself and takes HTTPS on the port outside 443 is sent to —
 * the DNS record and the router's forwarding stay theirs, said with the port.
 * Files given on the command line or by an agent are offered while they
 * serve the address; they aren't given here. An address saved before keeps
 * what it had until another is chosen here. With Leafen's certificate the
 * two steps left can go to an agent (AddressCertificateHandOff).
 */
export function AddressCertificateChoice({ session, status, address, value, disabled, onChange }: {
  session: Session;
  status: AddressCertificateStatus | null;
  /** The address typed, for the agent's text (AddressCertificateHandOff). */
  address: string;
  value: AddressCertificate;
  disabled: boolean;
  onChange(next: AddressCertificate): void;
}) {
  const { t } = useTranslation("serverConsole");
  const issuer = status?.addressIssuer || "Let's Encrypt";
  const port = status?.addressForwardPort ?? 443;
  const choices: Array<[AddressCertificate, string, string]> = [
    ["proxy", t("tunnel.certificateProxy"), t("tunnel.certificateProxyDescription")],
    ["automatic", t("tunnel.certificateAutomatic"), t("tunnel.certificateAutomaticDescription", { issuer, port, context: serverComputerContext() })],
  ];
  if (status?.addressCertificate === "own" || value === "own") {
    choices.push(["own", t("tunnel.certificateOwn"), t("tunnel.certificateOwnDescription", { port: status?.addressTlsPort ?? 443 })]);
  }
  const chosen = choices.find(([choice]) => choice === value) ?? choices[0];
  return (
    <>
      <SettingRow title={t("tunnel.certificate")} description={chosen[2]} data-tunnel-certificate-choice={chosen[0]}>
        <AppSelect look="setting" aria-label={t("tunnel.certificate")} value={chosen[0]} disabled={disabled}
          onChange={(event) => onChange(event.target.value as AddressCertificate)} data-tunnel-certificate>
          {choices.map(([choice, label]) => <option key={choice} value={choice}>{label}</option>)}
        </AppSelect>
      </SettingRow>
      {chosen[0] === "automatic" ? (
        <details className={`${styles.settingNote} ${dataStyles.fold}`} data-tunnel-certificate-facts>
          <summary>{t("remoteChoice.details")}</summary>
          <p>{t("tunnel.certificateAutomaticFact", { issuer })}</p>
        </details>
      ) : null}
      {chosen[0] === "automatic" ? <AddressCertificateHandOff session={session} status={status} address={address} /> : null}
    </>
  );
}

/**
 * What the address waits for, or what keeps it from its port — said while
 * your own address is chosen here, a refused one too (the setting stayed as
 * it was, so the server's mode may still be another).
 */
export function AddressCertificateState({ status, chosen }: { status: AddressCertificateStatus | null; chosen: boolean }) {
  const { t } = useTranslation("serverConsole");
  if (!status || !chosen) return null;
  return (
    <>
      {status.mode === "address" && status.stage === "certificate" ? (
        <p className={styles.organizationMeta} role="status" data-tunnel-certificate-stage>
          {t("tunnel.certificateGetting", { issuer: status.addressIssuer || "Let's Encrypt" })}</p>
      ) : null}
      {status.addressPortHeld ? (
        <p className={styles.errorText} role="alert" data-tunnel-port-held={status.addressPortHeld.port}>
          {t(status.addressPortHeld.program ? "tunnel.portHeld" : "tunnel.portHeldUnknown",
            { port: status.addressPortHeld.port, program: status.addressPortHeld.program, context: serverComputerContext() })}</p>
      ) : null}
    </>
  );
}
