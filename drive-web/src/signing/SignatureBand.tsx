// The band over a PDF signatures are asked of: how they stand, what a signer
// does about it, and the way to the details.
import { useState } from "react";
import { t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { Confirm } from "../share/parts";
import { useDrive } from "../state";
import { signaturesApi, type Signature } from "./signatures";

const states: Record<Signature["status"], MessageKey> = {
  NONE: "sign.waiting", PENDING: "sign.waiting", SIGNED: "sign.writing", COMPLETED: "sign.completed", DECLINED: "sign.declined", CANCELED: "sign.canceled",
};

export function SignatureBand({ signature, onChange, onSign, onDone, doneReady = false, onDetails, open }: {
  signature: Signature;
  onChange: (signature: Signature) => void;
  /** Goes to where it is signed; none there itself. */
  onSign?: () => void;
  /** Gives the signature, once the fields are filled in: for the page it is signed on. */
  onDone?: () => void;
  doneReady?: boolean;
  onDetails: () => void;
  /** Whether the details are shown. */
  open: boolean;
}) {
  const { fail } = useDrive();
  const [declining, setDeclining] = useState(false);
  const [busy, setBusy] = useState(false);
  const may = signature.capabilities;
  const decline = () => {
    setBusy(true);
    signaturesApi.decline(signature.fileId).then((now) => (setDeclining(false), setBusy(false), onChange(now)), (error: unknown) => (setDeclining(false), setBusy(false), fail(error)));
  };
  const mine = signature.signers?.some((signer) => signer.me && signer.status === "SIGNED");
  return (
    <div className={`sign-band ${signature.status.toLowerCase()}`} role="status">
      <Icon name="signature" size={24} />
      <span className="sign-band-said">{t(signature.status === "PENDING" && mine ? "sign.othersWaiting" : states[signature.status])}</span>
      {may.canSign && onSign && <button className="sign-band-main" onClick={onSign}>{t("sign.sign")}</button>}
      {may.canSign && onDone && <button className={`sign-band-main${doneReady ? "" : " soft"}`} onClick={onDone}>{t("sign.markDone")}</button>}
      {may.canDecline && <button onClick={() => setDeclining(true)}>{t("sign.decline")}</button>}
      {!open && <button onClick={onDetails}>{t("sign.details")}</button>}
      {declining && (
        <Confirm title={t("sign.declineTitle")} yes={t("sign.decline")} strong danger busy={busy} onYes={decline} onNo={() => setDeclining(false)}>
          <p>{t("sign.declineBody")}</p>
        </Confirm>
      )}
    </div>
  );
}
