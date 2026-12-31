import { FormEvent, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";

import { AppSelect } from "@/components/AppSelect";
import { confirmAction } from "@/components/ConfirmActionDialog";
import dialogs from "@/components/settings/DeveloperSettings.module.css";
import { styles } from "@/components/settings/workspaceSettingsOverviewStyles";
import { Plus } from "@/icons/leafen";
import { displayDateTime } from "@/lib/displayDate";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import type { SidebarMenuRow } from "@/components/sidebar/SidebarActionMenu";
import { CopyableValue } from "@/components/settings/CopyableValue";
import local from "@/components/settings/SettingsRows.module.css";
import { SettingsRowMenu } from "@/components/settings/SettingsRowMenu";
import own from "./WorkspaceOrganizationDomains.module.css";
import { joinSentences } from "@/lib/sentenceGap";

/** A connection a domain may sign in by, or "" for none. */
type ConnectionChoice = { value: string; label: string };
/** Adds a domain, for the connection chosen where the window asked. */
type AddDomain = (domain: string, onRefused: (reason: string) => void, chosen?: string) => Promise<void>;

type Translate = (key: string, options?: Record<string, unknown>) => string;

/** A domain as the list shows it: the server's, or one an organization's settings list. */
export type VerifiedDomainRow = {
  id: string;
  domain: string;
  status: string;
  recordName?: string;
  recordValue?: string;
  verificationCheckedAt?: string | number;
  verificationErrorCode?: string;
  verificationFound?: string;
};

/** What the last check of a domain found, in words (2026-10-16: "DNS 확인" said nothing). */
function domainCheckText(item: VerifiedDomainRow, t: Translate) {
  const time = displayDateTime(item.verificationCheckedAt ?? 0);
  const reason = item.verificationErrorCode === "record_mismatch"
    ? t("domainCheckMismatch", { found: item.verificationFound })
    : item.verificationErrorCode === "lookup_failed" ? t("domainCheckLookupFailed")
      : t("domainCheckMissing");
  return joinSentences([t("domainCheckedAt", { time }), reason]);
}

/** "새 도메인 추가": what it is for, the domain, and only "다음". It closes once the domain is
 *  added; a domain refused — one on the list already, or no domain name —
 *  keeps the window and what was typed, with the reason under the field,
 *  and nothing typed is asked for there, "다음" faint until there is
 *  (2026-12-09: the window closed at once, a verified domain added
 *  again went back to pending, and a bad one vanished behind a toast).
 *  Where the server has two connections or more, it says which one the
 *  domain is to sign in by, none until one is chosen (2026-12-31: it went to
 *  the first without a word, another company's). */
function DomainAddDialog({ connection, onAdd, onClose }: {
  connection?: { title: string; choices?: readonly ConnectionChoice[] };
  onAdd: AddDomain;
  onClose: () => void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const titleId = useId();
  const errorId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const [domain, setDomain] = useState("");
  const [chosen, setChosen] = useState(connection?.choices?.[0]?.value);
  const [adding, setAdding] = useState(false);
  const [error, setError] = useState("");
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: onClose, initialFocus: inputRef,
  });
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (adding) return;
    // An address's "@example.com" is its domain, as the allowed domains take it.
    const typed = domain.trim().replace(/^@/u, "");
    if (!typed) {
      setError(t("allowedEmailDomainInvalid"));
      inputRef.current?.focus();
      return;
    }
    setAdding(true);
    setError("");
    let refused = false;
    await onAdd(typed, (reason) => {
      refused = true;
      setError(reason);
    }, chosen);
    setAdding(false);
    if (!refused) onClose();
    else inputRef.current?.focus();
  };
  return createPortal(
    <div ref={overlayRef} className={dialogs.overlay} style={{ zIndex }} data-domain-add-dialog>
      <Backdrop className={dialogs.backdrop} onClick={onClose} />
      <section ref={dialogRef} className={`${dialogs.dialog} ${own.dialog}`} role="dialog" aria-modal="true" aria-labelledby={titleId}>
        <h2 id={titleId} className={own.title}>{t("domainAddTitle")}</h2>
        <form onSubmit={(event) => void submit(event)}>
          <p className={own.words}>{t("domainAddWords")}</p>
          <label className={own.field}>
            <input ref={inputRef} type="text" value={domain} aria-label={t("ariaOrgDomain")} placeholder="example.com"
              autoComplete="off" aria-invalid={error ? true : undefined} aria-describedby={error ? errorId : undefined}
              onChange={(event) => { setDomain(event.target.value); setError(""); }} />
          </label>
          {connection?.choices ? (
            <label className={own.connection}>
              <span>{connection.title}</span>
              <AppSelect aria-label={connection.title} value={chosen} data-domain-add-connection onChange={(event) => { setChosen(event.target.value); setError(""); }}>
                {connection.choices.map(({ value, label }) => <option key={value} value={value}>{label}</option>)}
              </AppSelect>
            </label>
          ) : null}
          {error ? <p id={errorId} className={own.error} role="alert" data-error>{error}</p> : null}
          <button type="submit" className={own.next} disabled={adding} aria-disabled={!domain.trim() || undefined} aria-busy={adding || undefined}>
            {t("domainAddNext")}
          </button>
        </form>
      </section>
    </div>,
    document.body,
  );
}

/**
 * "인증된 도메인": the words and "+ 도메인 추가" in a row, then a table of
 * domains and their states, and the SSO connection each signs in by where
 * the list says. A domain still to verify says what to publish under its
 * row. Someone who keeps the list adds, checks and removes domains, and
 * gives one to a connection (`menu`); anyone else reads it.
 */
export function WorkspaceOrganizationDomains<Row extends VerifiedDomainRow>({
  domains,
  canManage,
  disabled,
  onAdd,
  onVerify,
  onRemove,
  connection,
  menu,
}: {
  domains: Row[];
  canManage: boolean;
  disabled: boolean;
  onAdd?: AddDomain;
  onVerify?: (row: Row) => void;
  onRemove?: (row: Row) => void;
  /** The connection a domain signs in by, as a column; none without it. `choices` are those asked for a new one, where it is asked. */
  connection?: { title: string; of: (row: Row) => string; choices?: readonly ConnectionChoice[] };
  /** More of a row's menu, before its removal. */
  menu?: (row: Row) => SidebarMenuRow[];
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [adding, setAdding] = useState(false);
  const remove = async (item: Row) => {
    if (!await confirmAction({
      message: t("domainRemoveConfirm", { domain: item.domain }), detail: t("domainRemoveConfirmDetail"),
      confirmLabel: t("remove"), danger: true,
    })) return;
    onRemove?.(item);
  };
  const columns = connection ? 4 : 3;
  return (
    <div className={local.block}>
      <div className={styles.securityRow}>
        <div className={styles.securityInstruction}>
          <strong>{t("verifiedDomainsTitle")}</strong>
          <span>{t("verifiedDomainsDescription")}</span>
        </div>
        {canManage && onAdd ? (
          <button type="button" className={local.addLink} disabled={disabled} data-domain-add onClick={() => setAdding(true)}>
            <Plus size="small" aria-hidden="true" />{t("addDomain")}
          </button>
        ) : null}
      </div>
      <table className={`${local.table} ${own.domains}`}>
        <thead>
          <tr>
            <th>{t("domainsTitle")}</th>
            {connection ? <th>{connection.title}</th> : null}
            <th>{t("domainStatusColumn")}</th>
            <th aria-label={t("domainActionsColumn")} />
          </tr>
        </thead>
        <tbody>
          {domains.length ? domains.map((item) => {
            const verified = item.status === "verified";
            return (
              <tr key={item.id} data-domain-row={item.domain}>
                <td>
                  <strong>{item.domain}</strong>
                  {!verified && item.recordName && item.recordValue ? (
                    <span className={local.verification}>
                      {t("dnsTxtInstructions")}
                      <CopyableValue value={item.recordName} />
                      <CopyableValue value={item.recordValue} />
                      {item.verificationCheckedAt ? (
                        <span role="status" data-domain-check={item.verificationErrorCode || "pending"}>
                          {domainCheckText(item, t)}
                        </span>
                      ) : null}
                    </span>
                  ) : null}
                </td>
                {connection ? <td data-domain-connection>{connection.of(item)}</td> : null}
                <td>{verified ? t("statusVerified") : t("statusPending")}</td>
                <td className={local.actions}>
                  {canManage ? (
                    <SettingsRowMenu label={t("organizationMemberMenu", { name: item.domain })} data={{ "data-domain-menu": item.id }} rows={[
                      ...(!verified && onVerify ? [{ key: "check", label: t("checkVerification"), disabled, run: () => onVerify(item) }] : []),
                      ...(menu ? menu(item) : []),
                      ...(onRemove ? [{ key: "remove", label: t("remove"), danger: true, disabled, run: () => void remove(item) }] : []),
                    ]} />
                  ) : null}
                </td>
              </tr>
            );
          }) : <tr><td colSpan={columns} className={local.empty}>{t("noDomains")}</td></tr>}
        </tbody>
      </table>
      {adding && onAdd ? <DomainAddDialog connection={connection} onClose={() => setAdding(false)} onAdd={onAdd} /> : null}
    </div>
  );
}
