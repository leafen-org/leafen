import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { AuthSession } from "@/authWire.generated";
import { enterpriseSAMLErrorCodes } from "@/enterpriseSAMLWire.generated";
import { changeGoesElsewhere } from "@/lib/changesElsewhere";
import { useDeviceCode } from "@/lib/useDeviceCode";
import { useQRCode } from "@/lib/useQRCode";
import { LocalAddressHint, OutsideAccessFirst } from "@/components/product/LocalAddressHint";
import type { Session } from "@/types";
import { styles } from "./accountSettingsStyles";
import devices from "./AccountDevices.module.css";
import { imeComposing } from "@/lib/fieldKeyBoundary";
import { errorField } from "@/lib/errorField";
import { ADDRESS_NOT_LEAFEN_CODE } from "@/lib/addressNotLeafen";
import { linkReach } from "@/lib/serverFacts";
import { unitsLeft } from "@/lib/serverClock";
import { userErrorText } from "@/lib/settingsErrors";

/** A refusal the device code won't be tried again after: an answer below 500, not a limit to wait out, or a server's whose data is another's. */
function refusal(error: unknown) {
  const status = errorField(error, "status");
  return changeGoesElsewhere(error) || typeof status === "number" && status >= 400 && status < 500 && status !== 429;
}

/**
 * "새 기기 로그인" above the account's devices (account_device_codes.go): a QR
 * of the server's address with a one-time code, for a phone or another
 * computer to scan, and the same code to type under the sign-in screen's
 * "코드로 로그인". A new code comes before the last runs out; closing
 * ends it. Once a device joins, the panel says so and the list shows it;
 * once that device is signed out (`sessions`, the account's sign-ins as the
 * list has them), the panel closes rather than say it is still signed in.
 * Standing, it is the workspace menu's "새 기기 로그인" window's body: the
 * panel alone, open while the window is, a new code once a joined device
 * is signed out.
 * On a server only its own computer opens, no QR: no phone could open it.
 * Outside access comes first there, and the code is small, for another
 * browser that opens the server already.
 */
export function AccountAddDevice({ session, sessions, onToggle, onLeave, standing = false }: {
  session: Session;
  /** The account's sign-ins as the list has them, read again while it is open. */
  sessions: readonly AuthSession[] | null;
  /** Opening or closing the panel: what the last device action said is put away. */
  onToggle?: () => void;
  /** The window it stands in closes as the setting for outside access opens. */
  onLeave?: () => void;
  /** The panel alone, always open, in a window of its own. */
  standing?: boolean;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [opened, setOpen] = useState(false);
  const open = standing || opened;
  // The sign-ins the joined device made, empty until one joins.
  const [joinedAs, setJoinedAs] = useState<string[]>([]);
  const joined = joinedAs.length > 0;
  const { code, failed } = useDeviceCode(session, open && !joined);
  // As the code's own address says, and until one is made the address it will have.
  const local = linkReach(code?.url) === "loopback";
  const picture = useQRCode(local ? "" : code?.url ?? "", 176);
  const [now, setNow] = useState(() => Date.now());
  // The sign-ins there were when the panel opened: a device that joins is a new one among them.
  const seen = useRef<Set<string> | null>(null);

  useEffect(() => {
    if (!open || joined) return undefined;
    const tick = setInterval(() => setNow(Date.now()), 1_000);
    return () => clearInterval(tick);
  }, [open, joined]);

  useEffect(() => {
    if (!open || joined || !sessions) return;
    // Opened before the list was read: what there was is the first read.
    seen.current ??= new Set(sessions.map((item) => item.id));
    const known = seen.current;
    const added = sessions.filter((item) => item.registered && !known.has(item.id)).map((item) => item.id);
    if (added.length) setJoinedAs(added);
  }, [joined, open, sessions]);

  // Gone from the list, the joined device was signed out.
  useEffect(() => {
    if (!joinedAs.length || !sessions) return;
    if (!joinedAs.some((id) => sessions.some((item) => item.id === id))) {
      setJoinedAs([]);
      setOpen(false);
    }
  }, [joinedAs, sessions]);

  // What is left on the server's clock, to the nearest minute: a ten-minute code reads 10, never 11 (lib/serverClock.ts).
  const minutes = code ? unitsLeft(code.expiresAt, 60_000, now) : 0;
  // Escape in the open panel or on its button puts the panel away first and
  // gives its button the keys.
  const toggle = useRef<HTMLButtonElement>(null);
  return (
    <div className={devices.addDevice} data-account-add-device={open ? (joined ? "joined" : "open") : "closed"}
      onKeyDown={(event) => {
        if (standing || !open || event.key !== "Escape" || event.defaultPrevented || imeComposing(event)) return;
        event.preventDefault();
        event.stopPropagation();
        setOpen(false);
        onToggle?.();
        toggle.current?.focus();
      }}>
      {standing ? null : <div className={styles.securityRow}>
        <div className={styles.securityInstruction}><strong>{t("addDevice")}</strong><span>{t("addDeviceDesc")}</span></div>
        <button ref={toggle} type="button" className={styles.secondaryButton} aria-expanded={open}
          onClick={() => {
            seen.current = sessions ? new Set(sessions.map((item) => item.id)) : null;
            setJoinedAs([]);
            setOpen((value) => !value);
            onToggle?.();
          }}>
          {open ? t("addDeviceClose") : t("addDevice")}
        </button>
      </div>}
      {open ? (
        <div className={devices.addDevicePanel} role="group" aria-label={t("addDevice")}>
          {joined ? <p className={devices.addDeviceJoined} role="status">{t("addDeviceJoined")}</p> : failed ? (
            // Single sign-on only isn't a failure here: the new device signs in with the company account.
            errorField(failed, "code") === enterpriseSAMLErrorCodes.required
              ? <p className={devices.addDeviceJoined} role="status" data-account-device-sso>{t("addDeviceSSO")}</p>
              // At an address that no longer reaches Leafen (a quick tunnel's, gone as Leafen started again)
              // no try here can make one: the band at the top takes the new address, and this device goes on there.
              : errorField(failed, "code") === ADDRESS_NOT_LEAFEN_CODE
                ? <p className={styles.errorText} role="alert" data-account-device-address-gone>{t("addDeviceAddressGone")}</p>
              // A refusal stays one (useDeviceCode): it says why — an organization asking for a password and
              // 2-step verification, say — not that it waits for the server, whose answer it already is.
              : refusal(failed)
                ? <p className={styles.errorText} role="alert" data-account-device-refused>{userErrorText(failed, "")}</p>
              // It tries again by itself; nothing for the person to reload.
              : <p className={styles.errorText} role="alert">{t("addDeviceRetrying")}</p>
          ) : local ? (
            <div className={devices.addDeviceLocal} data-account-device-local>
              <OutsideAccessFirst session={session} onLeave={onLeave} />
              <div className={devices.addDeviceSteps}>
                <p>{t("addDeviceTypeWhereOpen")}</p>
                <code className={devices.addDeviceCode} data-small data-account-device-code>{code?.code ?? "····-····-····"}</code>
                {code ? <p className={styles.organizationMeta}>{t("addDeviceExpires", { count: minutes })}</p> : null}
              </div>
            </div>
          ) : (
            <>
              {/* The QR, and under it the host of the address it opens (as the phone offer's, SecondDeviceOffer). */}
              <div className={devices.addDeviceScan}>
                <div className={devices.addDeviceQR} aria-hidden={!picture}>
                  {picture ? <img src={picture} alt={t("addDeviceQRAlt")} width={176} height={176} /> : null}
                </div>
                {code ? <p className={devices.addDeviceHost} data-account-device-host data-address>{qrHost(code.url)}</p> : null}
              </div>
              <div className={devices.addDeviceSteps}>
                <p className={devices.addDeviceLead}>{t("addDeviceScan")}</p>
                <p>{t("addDeviceScanApp")}</p>
                <p>{t("addDeviceType")}</p>
                <code className={devices.addDeviceCode} data-account-device-code>{code?.code ?? "····-····-····"}</code>
                {code ? <p className={styles.organizationMeta}>{t("addDeviceExpires", { count: minutes })}</p> : null}
                {code ? <LocalAddressHint session={session} address={code.url} className={styles.organizationMeta} /> : null}
              </div>
            </>
          )}
        </div>
      ) : null}
    </div>
  );
}

/** The host of the address the QR opens. */
function qrHost(url: string): string {
  try {
    return new URL(url).host;
  } catch {
    return "";
  }
}
