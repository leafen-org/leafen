import { useEffect, useLayoutEffect, useState } from "react";
import { api } from "@/api";
import { SecondDeviceOffer } from "@/components/auth/SecondDeviceOffer";
import { outsideAddress } from "@/lib/addressReach";
import { phoneOfferHeld, settlePhoneOffer } from "@/lib/phoneOffer";
import type { PublicRuntimeConfig } from "@/lib/runtimeConfigContract";
import { fetchRuntimeConfig, subscribeRuntimeConfig } from "@/lib/runtimeConfigService";
import { publishedAddressFault, publishedAddressOpen } from "@/lib/serverOrigin";
import { useAfterTyping } from "@/lib/typingHold";
import type { Session } from "@/types";
import { BackupSignInScreen } from "./BackupSignInScreen";
import { FirstRunLayer } from "./FirstRunLayer";

/**
 * The phone a first setup on an address only this computer opens couldn't
 * offer: once the server has an
 * outside address that opens and the account still has one device, "이제
 * 휴대폰도 등록해 두세요" with its QR and code, once. An address the server's
 * check is still out for, or found nothing opening at, offers none until it
 * comes right (2026-12-22: the QR of one that opened nowhere). The address
 * choice's own last screen, which shows a phone's QR, settles it as well.
 */
export function PhoneOfferLater({ session, blocked, onSession }: { session: Session; blocked: boolean; onSession(session: Session): void }) {
  const [offering, setOffering] = useState(false);
  const [backup, setBackup] = useState(false);

  useEffect(() => {
    if (!phoneOfferHeld(session.user.id)) return undefined;
    let current = true;
    const consider = (config: PublicRuntimeConfig) => {
      if (publishedAddressFault(config)) setOffering(false);
      if (!outsideAddress(publishedAddressOpen(config)) || !phoneOfferHeld(session.user.id)) return;
      void api.listAuthSessions(session).then((sessions) => {
        if (!current) return;
        if (sessions.filter((item) => item.registered).length <= 1) setOffering(true);
        else settlePhoneOffer(session.user.id);
      }, () => undefined);
    };
    void fetchRuntimeConfig().then(({ config }) => { if (current) consider(config); }, () => undefined);
    const stop = subscribeRuntimeConfig(consider);
    return () => {
      current = false;
      stop();
    };
  }, [session]);

  // Settled while a window held it back — the one the address was opened from, its last screen showing a phone's QR —
  // it isn't offered once that closes.
  useLayoutEffect(() => {
    if (!blocked && !phoneOfferHeld(session.user.id)) setOffering(false);
  }, [blocked, session.user.id]);

  const clear = useAfterTyping(offering && !blocked);
  if (!clear) return null;
  // The phone is still to register: a backup sign-in comes back to the offer.
  if (backup) return <BackupSignInScreen session={session} onSession={onSession} onDone={() => setBackup(false)} />;
  const done = () => {
    settlePhoneOffer(session.user.id);
    setOffering(false);
  };
  // Escape lets it go as its "나중에" does.
  return (
    <FirstRunLayer view="phone" data={{ "data-phone-offer-later": "" }} onEscape={done}>
      <SecondDeviceOffer session={session} onDone={done} onBackup={() => setBackup(true)} />
    </FirstRunLayer>
  );
}
