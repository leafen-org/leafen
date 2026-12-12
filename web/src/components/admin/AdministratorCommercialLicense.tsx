import { useEffect, useRef, useState, type ChangeEvent } from "react";
import { useTranslation } from "react-i18next";
import { api } from "../../api";
import { LeafenApiError } from "@/apiTransport";
import type { CommercialLicense } from "@/lib/commercialLicense";
import { displayDate, displayDateTime } from "@/lib/displayDate";
import { productErrorMessage } from "../../lib/productErrorPresentation";
import type { Session } from "../../types";
import { ReadFailed } from "../ReadFailed";
import { SettingRow } from "./AdministratorSettingRows";
import styles from "./AdministratorSettingsPage.module.css";
import dataStyles from "./AdministratorDataManagement.module.css";
import own from "./AdministratorCommercialLicense.module.css";
import { fileAccept } from "@/lib/fileAccept";

/** The refusals this section says in its own words, by their codes. */
const refusalKeys: Record<string, string> = {
  LEAFEN_COMMERCIAL_LICENSE_FILE_INVALID: "license.invalid",
  LEAFEN_COMMERCIAL_LICENSE_SIGNATURE_UNTRUSTED: "license.untrusted",
  LEAFEN_COMMERCIAL_LICENSE_LIST_OFF: "license.unreachableOff",
  LEAFEN_COMMERCIAL_LICENSE_LIST_UNREACHABLE: "license.unreachable",
};

/** A license's day, as the date it names wherever the reader is. */
const day = (date: string) => displayDate(`${date}T12:00:00`);

/**
 * 설정 › 서버 › 일반's commercial license (commercial_license.go): the file
 * Leafen issued, put in here or by an administrator's agent, whether it holds
 * on this server today and why not, the members set against its seats — said
 * only, nothing is limited or sent — and its number checked against the
 * revoked ones when the administrator presses for it, never on its own.
 * Without a file the section says where one goes; every feature works the
 * same either way.
 */
export function AdministratorCommercialLicense({ session }: { session: Session }) {
  const { t } = useTranslation("serverConsole");
  const [license, setLicense] = useState<CommercialLicense | null>(null);
  const [busy, setBusy] = useState<"" | "file" | "remove" | "check">("");
  const [error, setError] = useState("");
  const [readError, setReadError] = useState("");
  const [readTurn, setReadTurn] = useState(0);
  const picker = useRef<HTMLInputElement>(null);
  const mounted = useRef(true);

  useEffect(() => {
    mounted.current = true;
    const controller = new AbortController();
    api.commercialLicense(session, controller.signal).then(setLicense).catch((cause) => {
      if (!controller.signal.aborted) setReadError(productErrorMessage(cause, "administratorCommercialLicense.read"));
    });
    return () => {
      mounted.current = false;
      controller.abort();
    };
  }, [readTurn, session]);

  async function act(kind: "file" | "remove" | "check", run: () => Promise<CommercialLicense>) {
    if (busy) return;
    setBusy(kind);
    setError("");
    try {
      const next = await run();
      if (mounted.current) setLicense(next);
    } catch (cause) {
      if (mounted.current) setError(refusalText(cause));
    } finally {
      if (mounted.current) setBusy("");
    }
  }

  function refusalText(cause: unknown) {
    const code = cause instanceof LeafenApiError ? cause.code : "";
    if (refusalKeys[code]) return t(refusalKeys[code]);
    return productErrorMessage(cause, "administratorCommercialLicense.save");
  }

  function chosen(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (!file) return;
    void act("file", async () => api.putCommercialLicense(session, await file.text()));
  }

  const terms = license?.license;
  const pick = (
    <input ref={picker} type="file" hidden accept={fileAccept(".leafen-license,.json,application/json,text/plain")} onChange={chosen} data-commercial-license-file />
  );
  const about = (
    <a className={own.about} href={license?.page ?? "https://leafen.org/commercial-license"} target="_blank" rel="noreferrer noopener">{t("license.about")}</a>
  );
  return (
    <section className={styles.section} aria-labelledby="administrator-license-title" data-commercial-license={license?.state}>
      <div id="administrator-license-title" className={styles.sectionTitle}>{t("license.title")}</div>
      {pick}
      {license && !terms ? (
        <div className={styles.settingRows}>
          <SettingRow title={license.state === "unverified" ? t("license.state.unverified") : t("license.none")}
            description={<>{license.state === "unverified" ? t("license.reason.unverified") : t("license.noneMeta")} {about}</>}>
            <span className={styles.sectionActions}>
              <button type="button" className={styles.secondaryButton} disabled={Boolean(busy)} onClick={() => picker.current?.click()}>
                {busy === "file" ? t("license.working") : license.state === "unverified" ? t("license.replace") : t("license.add")}
              </button>
              {license.state === "unverified" ? (
                <button type="button" className={styles.secondaryButton} disabled={Boolean(busy)}
                  onClick={() => void act("remove", () => api.removeCommercialLicense(session))}>{t("license.remove")}</button>
              ) : null}
            </span>
          </SettingRow>
        </div>
      ) : null}
      {license && terms ? (
        <div className={styles.settingRows}>
          <SettingRow title={t("license.status")} description={reasonText()}>
            <span className={styles.settingValue} data-commercial-license-held={license.held ? "true" : "false"}>{t(`license.state.${license.state}`)}</span>
          </SettingRow>
          <SettingRow title={t("license.number")} description={terms.temporary ? t("license.temporary") : undefined}>
            <code className={styles.settingValue}>{terms.number}</code>
          </SettingRow>
          <SettingRow title={t("license.licensee")}>
            <span className={styles.settingValue}>{terms.licensee} · {terms.country}</span>
          </SettingRow>
          <SettingRow title={t("license.term")}>
            <span className={styles.settingValue}>{t("license.termValue", { from: day(terms.validFrom), until: day(terms.validUntil) })}</span>
          </SettingRow>
          <SettingRow title={t("license.seats")} description={license.members ? t(license.members.members > license.members.seats ? "license.membersOver" : "license.membersWithin",
            { members: license.members.members, seats: license.members.seats }) : undefined}>
            <span className={styles.settingValue}>{terms.seats}</span>
          </SettingRow>
          <SettingRow title={terms.ownerEmail ? t("license.ownerEmail") : t("license.domain")}>
            <span className={styles.settingValue}>{terms.ownerEmail || terms.emailDomain}</span>
          </SettingRow>
          <SettingRow title={t("license.support")} description={t("license.supportMeta")}>
            <a className={styles.settingValue} href={`mailto:${terms.support}`}>{terms.support}</a>
          </SettingRow>
          <SettingRow title={t("license.revocation")} description={revocationText()}>
            <button type="button" className={styles.secondaryButton} disabled={Boolean(busy)}
              onClick={() => void act("check", () => api.checkCommercialLicense(session))}>
              {busy === "check" ? t("license.checking") : t("license.check")}
            </button>
          </SettingRow>
          <div className={styles.sectionActions}>
            <button type="button" className={styles.secondaryButton} disabled={Boolean(busy)} onClick={() => picker.current?.click()}>
              {busy === "file" ? t("license.working") : t("license.replace")}
            </button>
            <button type="button" className={styles.secondaryButton} disabled={Boolean(busy)}
              onClick={() => void act("remove", () => api.removeCommercialLicense(session))}>{t("license.remove")}</button>
            {about}
          </div>
        </div>
      ) : null}
      {!license && readError ? <ReadFailed message={readError} onRetry={() => { setReadError(""); setReadTurn((turn) => turn + 1); }} /> : (
        <div className={dataStyles.live} data-error={error ? "true" : undefined} role={error ? "alert" : "status"} aria-live="polite">
          {error}
        </div>
      )}
    </section>
  );

  function reasonText() {
    if (!license || !terms) return undefined;
    switch (license.state) {
      case "not_yet": return t("license.reason.not_yet", { date: day(terms.validFrom) });
      case "ended": return t("license.reason.ended", { date: day(terms.validUntil) });
      case "revoked": return t("license.reason.revoked");
      case "other_company": return terms.ownerEmail
        ? t("license.reason.otherOwner", { company: terms.licensee, email: terms.ownerEmail })
        : t("license.reason.otherDomain", { company: terms.licensee, domain: terms.emailDomain ?? "" });
      default: return undefined;
    }
  }

  function revocationText() {
    const checkedAt = license?.revocations?.checkedAt;
    if (!checkedAt) return t("license.revocationNever");
    const time = displayDateTime(checkedAt) || checkedAt;
    return license?.state === "revoked" ? t("license.revocationRevoked", { time }) : t("license.revocationClear", { time });
  }
}
