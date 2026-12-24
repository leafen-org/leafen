// How a request for signatures stands, beside its PDF: the signers, what was
// done when, the link of one who hasn't signed, and taking the request back.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useState } from "react";
import { linkTo } from "../api";
import { formatFull } from "../format";
import { stepped } from "../files/approvalParts";
import { t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { copyText } from "@leafen/shared-web/copyText";
import { Confirm, Face, PickButton } from "../share/parts";
import { sharingApi } from "../share/sharingApi";
import { useDrive } from "../state";
import "../files/approvals.css";
import { signaturesApi, type LogKind, type Signature, type Signer } from "./signatures";
import { namesTogether } from "../i18n/joined";

const heads: Record<Signature["status"], MessageKey> = {
  NONE: "sign.waitingHead", PENDING: "sign.waitingHead", SIGNED: "sign.writing", COMPLETED: "sign.completed", DECLINED: "sign.declined", CANCELED: "sign.canceled",
};
const signerStates: Record<Signer["status"], MessageKey> = { PENDING: "sign.pending", SIGNED: "sign.signed", DECLINED: "sign.refused" };
const steps: Record<LogKind, MessageKey> = {
  REQUESTED: "sign.log.requestedBy", SIGNED: "sign.log.signedBy", DECLINED: "sign.log.declinedBy", CANCELED: "sign.log.canceledBy", COMPLETED: "sign.log.completed", REMINDED: "sign.log.reminded",
};

/** How a signer stands: waited for only while the request goes on. */
function stood(signature: Signature, signer: Signer): string {
  if (signer.status === "SIGNED" && signer.signedTime) return t("sign.signedAt", { when: formatFull(signer.signedTime) });
  return t(signer.status === "PENDING" && signature.status !== "PENDING" ? "sign.unsigned" : signerStates[signer.status]);
}

export function SignatureDetails({ signature, onChange, onClose }: { signature: Signature; onChange: (signature: Signature) => void; onClose: () => void }) {
  const { notify, fail } = useDrive();
  const [canceling, setCanceling] = useState(false);
  const [busy, setBusy] = useState(false);
  const signers = signature.signers ?? [];
  const nameWhole = (who: { displayName: string; emailAddress: string }) => who.displayName || who.emailAddress;
  const nameOf = (who?: { displayName: string; emailAddress: string; me: boolean }) => (who ? (who.me ? t("owner.me") : who.displayName || who.emailAddress) : "");
  const copy = async (signer: Signer) => {
    try {
      const link = signer.pendingInvite && signer.leafenPermissionId ? await sharingApi.invitationLink(signature.fileId, signer.leafenPermissionId) : linkTo(`/drive/file/d/${signature.fileId}/sign`);
      if (await copyText(link)) notify(t("toast.linkCopied"));
    } catch (error) {
      fail(error);
    }
  };
  const cancel = () => {
    setBusy(true);
    signaturesApi.cancel(signature.fileId).then((now) => (setCanceling(false), setBusy(false), onChange(now), notify(t("sign.canceled"))), (error: unknown) => (setCanceling(false), setBusy(false), fail(error)));
  };
  return (
    <aside className="sign-panel details" aria-label={t("sign.title")}>
      <header>
        <Icon name="signature" size={22} />
        <h2>{t("sign.title")}</h2>
        {signature.capabilities.canCancel && <PickButton name={t("row.more")} className="sign-more" label={<Icon name="more" size={20} />} picks={[{ label: t("sign.cancel"), onPick: () => setCanceling(true) }]} />}
        <button className="icon-button small on-dark" aria-label={t("preview.close")} onClick={onClose}>
          <Icon name="close" size={20} />
        </button>
      </header>
      <section>
        <p className="sign-state">{t(heads[signature.status])}</p>
        {signature.message && <blockquote data-own-words>{signature.message}</blockquote>}
        <h3>{t("sign.signers", { count: signers.length })}</h3>
        {signers.map((signer, index) => (
          <div key={index} className="sign-person">
            <span className="approval-face">
              <Face name={signer.user.displayName || signer.user.emailAddress} unknown={signer.pendingInvite} />
              {(signer.status !== "PENDING" || signature.status === "PENDING") && (
                <span className={`approval-mark ${signer.status === "SIGNED" ? "approved" : signer.status.toLowerCase()}`}>
                  <Icon name={signer.status === "SIGNED" ? "check" : signer.status === "DECLINED" ? "close" : "clock"} size={12} />
                </span>
              )}
            </span>
            <span className="grow">
              <span>{nameOf(signer.user)}</span>
              <span className="muted">{stood(signature, signer)}</span>
            </span>
            {signature.status === "PENDING" && signer.status === "PENDING" && (signer.leafenPermissionId || signer.me) && (
              <PickButton name={t("sign.signerMore", { name: nameOf(signer.user) })} className="sign-more" label={<Icon name="more" size={18} />} picks={[{ label: t("sign.copyLink"), onPick: () => void copy(signer) }]} />
            )}
          </div>
        ))}
        <h3>{t("sign.activity")}</h3>
        <ol className="sign-log">
          {signature.log?.map((step, index) => (
            <li key={index}>
              <span className="sign-step">{step.user ? <Face name={nameWhole(step.user)} /> : <Icon name="signature" size={20} />}</span>
              <span className="grow">
                <span>{sentencePlaces({ who: step.user && <b>{nameWhole(step.user)}</b> },
                  (at) => t(steps[step.kind], { names: namesTogether(signers.map((signer) => nameWhole(signer.user))), ...at }))}</span>
                <span className="muted">{stepped(step.time)}</span>
              </span>
            </li>
          ))}
        </ol>
      </section>
      {canceling && (
        <Confirm title={t("sign.cancelTitle")} yes={t("sign.cancel")} no={t("sign.close")} strong busy={busy} onYes={cancel} onNo={() => setCanceling(false)}>
          <p>{t("sign.cancelBody")}</p>
        </Confirm>
      )}
    </aside>
  );
}
