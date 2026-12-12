import { Trans, useTranslation } from "react-i18next";

import { WarningIcon } from "@/icons/leafen/automationIcons";
import styles from "./MCPAuthorizationPage.module.css";

/**
 * Where a consent's code goes back once the person allows it, and what
 * vouches for the name of the program asking, as the server says: in the
 * card just above its buttons. `name` is "unverified" for a name the program gave itself
 * (anyone may register one), in the warning's colours; "verified" for one a
 * domain published (`verifiedDomain`); "server" for an app this server's
 * administrator set up. `confirm`, when the server asks for it (a name
 * nothing vouches for, sending the code off this computer), is the one tick
 * that the person knows that address, which the card's allow waits for.
 */
export function ConsentReturnPlace({ host, here, name, verifiedDomain, confirm }: {
  host: string;
  here: boolean;
  name: "unverified" | "verified" | "server";
  verifiedDomain?: string;
  confirm?: { checked: boolean; disabled: boolean; onChange: (checked: boolean) => void };
}) {
  const { t } = useTranslation("authGate");
  const unverified = name === "unverified";
  return (
    <div className={styles.origin} role="note" data-consent-name={name} data-consent-return-host={host}>
      {unverified ? <WarningIcon size="small" aria-hidden="true" /> : null}
      <div>
        <p>
          <Trans t={t} i18nKey={here ? "consentOrigin.returnsHere" : "consentOrigin.returnsTo"} values={{ host }}
            components={{ host: <strong /> }} />
        </p>
        {name === "verified" && verifiedDomain ? (
          <p><Trans t={t} i18nKey="consentOrigin.publishedBy" values={{ host: verifiedDomain }} components={{ host: <strong /> }} /></p>
        ) : name === "server" ? (
          <p>{t("consentOrigin.serverNamed")}</p>
        ) : (
          <p>{t("consentOrigin.selfNamed")}</p>
        )}
        {confirm ? (
          <label className={styles.originConfirm} data-consent-confirm-return>
            <input type="checkbox" checked={confirm.checked} disabled={confirm.disabled}
              onChange={(event) => confirm.onChange(event.target.checked)} />
            <span>{t("consentOrigin.trustAddress")}</span>
          </label>
        ) : null}
      </div>
    </div>
  );
}
