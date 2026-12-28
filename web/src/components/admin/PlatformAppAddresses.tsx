import { useState } from "react";
import { useTranslation } from "react-i18next";
import { fieldEscape } from "@/lib/fieldKeyBoundary";
import { ownWords } from "@/lib/textDirection";
import type { Session } from "@/types";
import { confirmAction } from "../ConfirmActionDialog";
import { PlatformAppCertificate } from "./PlatformAppCertificate";
import {
  keepPlatformAddress, removePlatformAddress, setPlatformCertificate,
  type PlatformAddress, type PlatformAddressMay, type PlatformConnections, type PlatformSetting,
} from "./platformAppsApi";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppAddresses.module.css";

/** An address with no scheme is a host and a port: only its port is checked. */
const portAlone = (address: string) => !address.includes("://");

/** Whether an address is a site's whole, every address of it reached. */
function wholeSite(address: string) {
  try {
    return !portAlone(address) && new URL(address).pathname === "/";
  } catch {
    return false;
  }
}

/** What is typed of an address, anew or in place of the one that has its number. */
type Typed = { number?: number; name: string; address: string; allow: PlatformAddressMay[] };

/**
 * A list of addresses the administrator keeps for an app that can't know them
 * beforehand (docs/platform-apps.md "A list of addresses"): each with a name,
 * what the app may do there, and where it leads, the private network and the
 * server's own machine said. The app calls one by its number, which stays its
 * own; it reads the list and can't write it.
 */
export function PlatformAppAddresses({ session, appId, setting, busy, onChange }: {
  session: Session;
  appId: string;
  setting: PlatformSetting;
  busy: boolean;
  /** Runs a change and shows what stands after it: "" once done, or why it isn't. */
  onChange(change: () => Promise<PlatformConnections>, line: string): Promise<string>;
}) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const [typed, setTyped] = useState<Typed | null>(null);
  const [refused, setRefused] = useState<{ at?: number; why: string } | null>(null);
  const lines = setting.lines ?? [], may = setting.allow ?? [], most = setting.most ?? 0;
  const said = (allow: readonly PlatformAddressMay[]) => allow.map((each) => t(`apps.platform.addresses.may.${each}`)).join(" · ");
  const failed = "apps.platform.addresses.failed";

  function open(line?: PlatformAddress) {
    setRefused(null);
    // Sending is checked by a press of theirs alone, but where it is all the app asks.
    setTyped(line ? { number: line.number, name: line.name, address: line.address, allow: line.allow }
      : { name: "", address: "", allow: may.length === 1 ? may : may.filter((each) => each !== "send") });
  }

  async function save(line: Typed) {
    const allow = portAlone(line.address.trim()) ? may.filter((each) => each === "port") : line.allow;
    const why = await onChange(() => keepPlatformAddress(session, appId, setting.key, { ...line, allow }), failed);
    if (why) setRefused({ at: line.number, why });
    else setTyped(null);
  }

  async function remove(line: PlatformAddress) {
    if (!(await confirmAction({ message: t("apps.platform.addresses.removeConfirm", { name: line.name }), detail: t("apps.platform.addresses.removeConfirmDetail"),
      confirmLabel: t("apps.platform.addresses.remove"), danger: true }))) return;
    const why = await onChange(() => removePlatformAddress(session, appId, setting.key, line.number), failed);
    setRefused(why ? { at: line.number, why } : null);
  }

  const form = (line: Typed) => (
    <form className={own.form} data-platform-app-address-form={line.number ?? "new"}
      onSubmit={(event) => { event.preventDefault(); void save(line); }}
      onKeyDown={(event) => { if (fieldEscape(event)) { event.stopPropagation(); setTyped(null); setRefused(null); } }}>
      <label>
        <span>{t("apps.platform.addresses.name")}</span>
        <input type="text" autoFocus autoComplete="off" maxLength={60} disabled={busy} value={line.name}
          onChange={(event) => { setTyped({ ...line, name: event.target.value }); setRefused(null); }} />
      </label>
      <label>
        <span>{t("apps.platform.addresses.address")}</span>
        <input type="text" autoComplete="off" spellCheck={false} dir="ltr" disabled={busy} value={line.address} placeholder={t("apps.platform.addresses.placeholder")}
          onChange={(event) => { setTyped({ ...line, address: event.target.value }); setRefused(null); }} />
      </label>
      <p className={styles.note}>{t("apps.platform.addresses.hint")}</p>
      <fieldset className={own.may}>
        <legend>{t("apps.platform.addresses.label")}</legend>
        {may.map((each) => {
          const closed = each !== "port" && line.address.trim() !== "" && portAlone(line.address) && /:\d+\s*$/u.test(line.address);
          return (
            <label key={each}>
              <input type="checkbox" disabled={busy || closed} checked={!closed && line.allow.includes(each)}
                onChange={(event) => { setTyped({ ...line, allow: may.filter((one) => (one === each ? event.target.checked : line.allow.includes(one))) }); setRefused(null); }} />
              <span>{t(`apps.platform.addresses.may.${each}`)}</span>
            </label>
          );
        })}
      </fieldset>
      {refused ? <p className={styles.error} role="alert">{refused.why}</p> : null}
      <div className={own.actions}>
        <button type="submit" className={styles.primary} disabled={busy || !line.name.trim() || !line.address.trim()}>{t("apps.secrets.save")}</button>
        <button type="button" className={styles.secondary} disabled={busy} onClick={() => { setTyped(null); setRefused(null); }}>{t("common:actions.cancel")}</button>
      </div>
    </form>
  );

  return (
    <section className={own.list} data-platform-app-addresses={setting.key} aria-label={setting.name}>
      <h3 className={styles.permissionsTitle} {...ownWords()}>{setting.name}</h3>
      {setting.help ? <p className={styles.note} {...ownWords()}>{setting.help}</p> : null}
      <p className={styles.note}>{t(lines.length ? "apps.platform.addresses.note" : "apps.platform.addresses.none")}</p>
      {lines.map((line) => typed?.number === line.number ? <div key={line.number} className={own.line}>{form(typed)}</div> : (
        <div key={line.number} className={own.line} data-platform-app-address={line.number}>
          <span className={styles.secretName}>
            <strong {...ownWords()}>{line.name}</strong>
            <span dir="ltr" className={own.address}>{line.address}</span>
            <span>{[said(line.allow), ...(line.inside ? [t("apps.platform.privateNetwork")] : []), ...(line.here ? [t("apps.platform.addresses.here")] : []),
              ...(wholeSite(line.address) && line.allow.some((each) => each !== "port") ? [t("apps.platform.addresses.whole")] : [])].filter(Boolean).join(" · ")}</span>
          </span>
          <button type="button" className={styles.secondary} disabled={busy} onClick={() => open(line)}>{t("apps.platform.addresses.edit")}</button>
          <button type="button" className={styles.secondary} disabled={busy} onClick={() => void remove(line)}>{t("apps.platform.addresses.remove")}</button>
          {line.certified && line.allow.some((each) => each !== "port") ? (
            <div className={own.under}>
              <PlatformAppCertificate setting={{ key: `${setting.key}#${line.number}`, name: line.name, certificate: line.certificate }} busy={busy}
                onSave={(certificate) => onChange(() => setPlatformCertificate(session, appId, `${setting.key}#${line.number}`, certificate), "apps.platform.certificate.failed")} />
            </div>
          ) : null}
          {!typed && refused?.at === line.number ? <p className={`${styles.error} ${own.under}`} role="alert">{refused.why}</p> : null}
        </div>
      ))}
      {typed && typed.number === undefined ? form(typed)
        : lines.length >= most ? <p className={styles.note}>{t("apps.platform.addresses.full", { count: most })}</p>
          : <button type="button" className={`${styles.secondary} ${own.add}`} disabled={busy} data-platform-app-address-add onClick={() => open()}>{t("apps.platform.addresses.add")}</button>}
    </section>
  );
}
