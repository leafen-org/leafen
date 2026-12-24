// The panel beside a PDF that puts fields to sign on it: for which signer,
// the fields each is dragged from — or pressed, to put one in the middle of
// the page read —, and the way to ask for the signatures.
import { useEffect, useRef, useState, type PointerEvent as Press } from "react";
import { createPortal } from "react-dom";
import { randomUUID } from "@leafen/shared-web/browserCrypto";
import { Dialog } from "../dialogs/Dialog";
import { t } from "../i18n";
import { Icon } from "../icons";
import { PickButton } from "../share/parts";
import { announce } from "../shell/announcing";
import { useDrive } from "../state";
import "../files/approvals.css";
import { fieldIcon, SignerName, within } from "./FieldLayer";
import { colourOf, FIELD_SIZE, FIELDS_MOST, SIGNERS_MOST, type FieldType, type Places, type SignField } from "./signatures";
import type { PageBox } from "./usePageBoxes";

const given: FieldType[] = ["signature", "initials", "name", "text"];

export function SignPanel({ places, signer, onSigner, onPlaces, boxes, doc, at, onRequest, onClose }: {
  places: Places; signer: number; onSigner: (signer: number) => void; onPlaces: (places: Places) => void;
  boxes: PageBox[]; /** The document, whose corner the boxes are from. */ doc: () => HTMLElement | null; /** The page read. */ at: number; onRequest: () => void; onClose: () => void;
}) {
  const { openDialog, notify } = useDrive();
  const [ghost, setGhost] = useState<{ type: FieldType; x: number; y: number } | null>(null);
  const moved = useRef(false);
  const panel = useRef<HTMLElement>(null);
  // Opened, it has the keyboard, for its fields.
  useEffect(() => panel.current?.focus({ preventScroll: true }), []);
  const scaleOf = (box: PageBox) => box.width / 800;
  const put = (type: FieldType, box: PageBox, x: number, y: number) => {
    if (places.fields.length >= FIELDS_MOST) return notify(t("sign.fieldsMost", { count: FIELDS_MOST }));
    const scale = scaleOf(box);
    const rect = within({ x: x / box.width, y: y / box.height, w: (FIELD_SIZE.width * scale) / box.width, h: (FIELD_SIZE.height * scale) / box.height }, box);
    const field: SignField = { id: randomUUID(), signer, type, page: box.page, rect, ...(type === "text" ? { fontSize: 11 } : {}) };
    onPlaces({ ...places, fields: [...places.fields, field] });
    // It lies where it was put: what it asks waits for a press on it.
    announce(t("sign.placed", { type: t(`sign.type.${type}`) }));
  };
  const take = (type: FieldType) => (event: Press) => {
    if (event.button !== 0) return;
    moved.current = false;
    const from = { x: event.clientX, y: event.clientY };
    const move = (now: globalThis.PointerEvent) => {
      if (!moved.current && Math.hypot(now.clientX - from.x, now.clientY - from.y) < 4) return;
      moved.current = true;
      setGhost({ type, x: now.clientX, y: now.clientY });
    };
    const stop = (now: globalThis.PointerEvent) => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", stop);
      setGhost(null);
      const corner = doc()?.getBoundingClientRect();
      if (!moved.current || !corner) return;
      const x = now.clientX - corner.left;
      const y = now.clientY - corner.top;
      const box = boxes.find((each) => x >= each.left && x <= each.left + each.width && y >= each.top && y <= each.top + each.height);
      if (box) put(type, box, x - box.left, y - box.top);
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", stop);
  };
  const press = (type: FieldType) => () => {
    // The press that ended a drag put its field already.
    if (moved.current) return (moved.current = false, undefined);
    const box = boxes.find((each) => each.page === at) ?? boxes[0];
    if (!box) return;
    const scale = scaleOf(box);
    put(type, box, (box.width - FIELD_SIZE.width * scale) / 2, (box.height - FIELD_SIZE.height * scale) / 2);
  };
  const pill = (type: FieldType) => (
    <button key={type} className="sign-pill" onPointerDown={take(type)} onClick={press(type)}>
      <i className="sign-grip" aria-hidden />
      <Icon name={fieldIcon[type]} size={18} /> {t(`sign.type.${type}`)}
    </button>
  );
  const ready = places.fields.some((field) => field.type === "signature");
  return (
    <aside ref={panel} className="sign-panel" tabIndex={-1} aria-label={t("sign.title")}>
      <header>
        <Icon name="signature" size={22} />
        <h2>{t("sign.title")}</h2>
        <button className="icon-button small on-dark" aria-label={t("preview.close")} onClick={onClose}>
          <Icon name="close" size={20} />
        </button>
      </header>
      <section>
        <h3>{t("sign.forSigner")}</h3>
        <PickButton
          name={t("sign.forSigner")}
          className="boxed"
          start
          label={<SignerName places={places} signer={signer} />}
          picks={[
            ...places.signers.map((_, index) => ({ label: <SignerName places={places} signer={index} />, choice: true, checked: index === signer, onPick: () => onSigner(index) })),
            "separator",
            { label: t("sign.manage"), onPick: () => openDialog(<SignersDialog places={places} onSave={onPlaces} />) },
          ]}
        />
      </section>
      <section>
        <h3>{t("sign.dragGiven")}</h3>
        {given.map(pill)}
        <h3>{t("sign.dragFilled")}</h3>
        {pill("date")}
      </section>
      <footer>
        <span data-tip={ready ? undefined : t("sign.needsSignature")}><button className="share-pill filled" disabled={!ready} onClick={onRequest}>{t("sign.askNow")}</button></span>
      </footer>
      {ghost && createPortal(
        <div className="sign-field ghost" style={{ left: ghost.x, top: ghost.y, width: FIELD_SIZE.width, height: FIELD_SIZE.height, background: colourOf(signer) }}>
          <Icon name={fieldIcon[ghost.type]} size={16} />
        </div>,
        document.body,
      )}
    </aside>
  );
}

/** The signers' labels: names for whoever places the fields, each given an address as the signatures are asked for. */
function SignersDialog({ places, onSave }: { places: Places; onSave: (places: Places) => void }) {
  const { closeDialog } = useDrive();
  const [labels, setLabels] = useState(places.signers.map((name, was) => ({ name, was })));
  const whole = labels.every((label) => label.name.trim());
  const save = () => {
    // A signer taken away takes their fields.
    const now = new Map(labels.map((label, index) => [label.was, index]));
    onSave({ signers: labels.map((label) => label.name.trim()), fields: places.fields.filter((field) => now.has(field.signer)).map((field) => ({ ...field, signer: now.get(field.signer) ?? 0 })) });
    closeDialog();
  };
  return (
    <Dialog
      wide="signers"
      title={<span className="approval-title"><Icon name="person" size={22} /> {t("sign.manage")}</span>}
      actions={
        <>
          <button className="text-button" onClick={closeDialog}>{t("dialog.cancel")}</button>
          <button className="share-pill filled" disabled={!whole} onClick={save}>{t("share.save")}</button>
        </>
      }
    >
      <p className="dialog-text">{t("sign.signersMost", { count: SIGNERS_MOST })}</p>
      <div className="signer-labels">
        {labels.map((label, index) => (
          <div key={label.was} className="signer-label">
            <i style={{ background: colourOf(index) }} />
            <input
              className="text-field" aria-label={t("sign.labelOf", { n: index + 1 })} placeholder={t("sign.labelOf", { n: index + 1 })} maxLength={100} value={label.name}
              aria-invalid={!label.name.trim()} onChange={(event) => setLabels(labels.map((each) => (each === label ? { ...each, name: event.target.value } : each)))}
            />
            {labels.length > 1 ? (
              <button className="icon-button" aria-label={t("sign.removeSigner", { name: label.name || t("sign.labelOf", { n: index + 1 }) })} onClick={() => setLabels(labels.filter((each) => each !== label))}>
                <Icon name="trash" size={18} />
              </button>
            ) : <span />}
          </div>
        ))}
      </div>
      {!whole && <p className="error-text" role="alert">{t("sign.labelEmpty")}</p>}
      {labels.length < SIGNERS_MOST && (
        <button className="text-button sign-clear" onClick={() => setLabels([...labels, { name: "", was: Math.max(...labels.map((label) => label.was), places.signers.length - 1) + 1 }])}>
          {t("sign.addSigner")}
        </button>
      )}
    </Dialog>
  );
}
