import { useState } from "react";
import { useTranslation } from "react-i18next";
import { carryToAddress, useAddressCarry } from "@/lib/addressCarry";
import { isQuickTunnelAddress } from "@/lib/quickTunnelAddress";
import { UNREADABLE_SERVER_ADDRESS } from "@/lib/typedServerAddress";
import type { Session } from "@/types";
import styles from "../admin/BackupFailureNotice.module.css";
import own from "./AddressCarryBand.module.css";

const FAILURE_KEYS = {
  address: UNREADABLE_SERVER_ADDRESS,
  "not-leafen": "serverMoved.carry.failure.notLeafen",
  plain: "serverMoved.carry.failure.plain",
  "other-server": "serverMoved.carry.failure.otherServer",
  unproven: "serverMoved.carry.failure.unproven",
  locked: "serverMoved.carry.failure.locked",
  services: "serverMoved.carry.failure.services",
  "services-unknown": "serverMoved.carry.failure.servicesUnknown",
  unsent: "serverMoved.carry.failure.unsent",
  failed: "serverMoved.carry.failure.failed",
} as const;

/**
 * The band of a tab whose address no longer reaches Leafen (a quick tunnel's,
 * gone as Leafen started again at another): what happened, and a field for
 * the new address the administrator gives, which takes this tab there with
 * what it keeps and its sign-in (lib/addressCarry.ts); while that goes on,
 * how far it got, and why it didn't.
 */
export function AddressCarryBand({ session }: { session: Session }) {
  const { t } = useTranslation("app");
  const carry = useAddressCarry();
  const [address, setAddress] = useState("");
  const host = carry.origin ? new URL(carry.origin).host : "";
  // The page's own address, which its requests no longer go to once it carries on.
  const quick = isQuickTunnelAddress(window.location.origin);
  const text = carry.stage ? t(`serverMoved.carry.${carry.stage}`, { host })
    : carry.failure ? t(FAILURE_KEYS[carry.failure], { host })
    : t(quick ? "serverMoved.addressNotLeafenQuick" : "serverMoved.addressNotLeafen");
  const busy = carry.stage !== null;
  return (
    // An address written without https:// is taken too, as every server address field takes one (typedServerAddress.ts): the browser's own check of a url field would refuse it.
    <form className={styles.notice} role="alert" data-address-not-leafen data-address-carry={carry.stage ?? carry.failure ?? ""} noValidate
      onSubmit={(event) => {
        event.preventDefault();
        void carryToAddress(session, address);
      }}>
      <span className={styles.text} title={text}>{text}</span>
      <input className={own.address} type="url" inputMode="url" autoComplete="off" spellCheck={false} value={address}
        placeholder="https://" aria-label={t("serverMoved.carry.label")} disabled={busy}
        onChange={(event) => setAddress(event.target.value)} />
      <button type="submit" className={styles.action} disabled={busy || address.trim() === ""}>{t("serverMoved.carry.go")}</button>
    </form>
  );
}
