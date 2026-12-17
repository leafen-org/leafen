// The workspace menu's "모바일에서 로그인하기" (Sign in on mobile), in Slack's
// place, words and shape: a window whose code a phone scans. Leafen's phone apps come with the app
// stores, so until then the code is the account's one-time sign-in (the
// server's device codes, account_device_codes.go): scanned, it opens the
// messenger in the phone's browser signed in as this account, and the code
// beneath it goes into the sign-in screen's "코드로 로그인" — the way the
// sign-in screen's hint names. A new code comes before the last runs out;
// closing the window ends it.
import { useEffect, useState } from "react";
import type { AccountDeviceCode } from "@leafen/shared-web/authWire.generated";
import { API_ROOT, fetchSignedIn } from "@leafen/shared-web/signedInRequests";

import { Over } from "./Confirm";
import * as I from "./icons";
import type { Words } from "./words";

// How long before a code runs out the next one is made.
const RENEW_BEFORE_MS = 30_000;

async function makeCode(): Promise<AccountDeviceCode> {
  const answer = await fetchSignedIn(`${API_ROOT}/account/device-codes`, { method: "POST" });
  if (!answer.ok) throw new Error(`device code ${answer.status}`);
  return (await answer.json()) as AccountDeviceCode;
}

function endCode(code: AccountDeviceCode) {
  void fetchSignedIn(`${API_ROOT}/account/device-codes/${encodeURIComponent(code.id)}`, { method: "DELETE" }).catch(() => undefined);
}

export function MobileApp({ t, workspace, onClose }: { t: Words; workspace: string; onClose: () => void }) {
  const [code, setCode] = useState<AccountDeviceCode | null>(null);
  const [failed, setFailed] = useState(false);
  const [picture, setPicture] = useState("");
  useEffect(() => {
    let alive = true;
    let made: AccountDeviceCode | null = null;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const next = () => {
      void makeCode().then((one) => {
        if (!alive) return endCode(one);
        if (made) endCode(made);
        made = one;
        setCode(one);
        setFailed(false);
        timer = setTimeout(next, Math.max(5_000, one.expiresAt - Date.now() - RENEW_BEFORE_MS));
      }, () => alive && setFailed(true));
    };
    next();
    return () => {
      alive = false;
      clearTimeout(timer);
      if (made) endCode(made);
    };
  }, []);
  useEffect(() => {
    if (!code) return;
    let alive = true;
    // Signed in, the phone opens the messenger.
    const link = `${code.url}${code.url.includes("?") ? "&" : "?"}next=${encodeURIComponent("/messenger/")}`;
    void import("qrcode").then((qr) => qr.toDataURL(link, { margin: 1, width: 360 })).then((url) => alive && setPicture(url), () => undefined);
    return () => {
      alive = false;
    };
  }, [code]);
  return (
    <Over onClose={onClose}>
      <div className="m-modal m-qr-window m-mobile-app" role="dialog" aria-label={t("mobileAppTitle", { workspace })} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("mobileAppTitle", { workspace })}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        <p>{t("mobileAppHelp")}</p>
        {failed && <p className="m-kit-wrong" role="alert">{t("apiDown")}</p>}
        {picture && <img className="m-invite-qr" src={picture} alt={t("qrCode")} width={148} height={148} />}
        {code && <p className="m-mobile-code-help">{t("mobileAppCode")}</p>}
        {code && <strong className="m-mobile-code">{code.code}</strong>}
        <p className="m-dim m-mobile-later">{t("mobileAppLater")}</p>
      </div>
    </Over>
  );
}
