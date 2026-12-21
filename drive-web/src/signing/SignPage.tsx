// Where a signer signs a PDF (/drive/file/d/<ID>/sign): its pages with their
// own fields to fill in, a tag that goes from one to the next, and the band
// that gives the signatures once all are filled in. Someone who isn't waited
// for sees the PDF.
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api, type DriveFile } from "../api";
import { useActions } from "../files/actions";
import { Dialog } from "../dialogs/Dialog";
import { shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { Split } from "../preview/Head";
import { nextZoom, PAGE_WIDTH } from "../preview/kinds";
import type { PdfDocument } from "../preview/pdf";
import { PdfView } from "../preview/PdfView";
import { usePages } from "../preview/usePages";
import { ApiError } from "../refusals";
import { go } from "../router";
import { useQuickShare } from "../share/quickShare";
import { useDrive } from "../state";
import { AccessNeeded } from "../views/AccessNeeded";
import { AdoptDialog, initialsOf } from "./AdoptDialog";
import { Given } from "./FieldLayer";
import { SignatureBand } from "./SignatureBand";
import { SignatureDetails } from "./SignatureDetails";
import { signaturesApi, type Mark, type Signature, type SignField } from "./signatures";
import { usePageBoxes } from "./usePageBoxes";
import "../preview/preview.css";
import "./signing.css";
import { tabTitle } from "../shell/tabTitle";

export function SignPage({ id }: { id: string }) {
  const { about, fail, openDialog, closeDialog } = useDrive();
  const actions = useActions();
  const [file, setFile] = useState<DriveFile | null>(null);
  const [missing, setMissing] = useState(false);
  const [failed, setFailed] = useState<string | null>(null);
  const [signature, setSignature] = useState<Signature | null>(null);
  const [pdf, setPdf] = useState<PdfDocument | null>(null);
  const [zoom, setZoom] = useState(100);
  const [drawn, setDrawn] = useState(0);
  const [details, setDetails] = useState(false);
  const [name, setName] = useState(about.user.displayName);
  const [mark, setMark] = useState<Mark | null>(null);
  const [initials, setInitials] = useState<Mark | null>(null);
  const [named, setNamed] = useState(false);
  const [texts, setTexts] = useState<Record<string, string>>({});
  const [at, setAt] = useState<string | null>(null);
  const [adopting, setAdopting] = useState<SignField | null>(null);
  const stage = useRef<HTMLDivElement>(null);
  const doc = useRef<HTMLDivElement>(null);
  const boxes = usePageBoxes(doc, drawn, zoom, details);
  const { pages, goPage } = usePages({ doc, stage, drawn, on: true, count: pdf?.numPages, id });
  const quick = useQuickShare(file);
  const fitZoom = () => setZoom(Math.max(25, Math.round((((stage.current?.clientWidth ?? PAGE_WIDTH) - 32) / PAGE_WIDTH) * 100)));
  // Where a page is wider than the window, it starts as wide as the window.
  useEffect(() => {
    if ((stage.current?.clientWidth ?? PAGE_WIDTH) - 32 < PAGE_WIDTH) fitZoom();
  }, [id]);
  useEffect(() => {
    let live = true;
    Promise.all([api.get(id), signaturesApi.get(id)]).then(
      ([found, asked]) => {
        if (!live) return;
        if (!asked.capabilities.canSign) return go(`/drive/file/d/${id}/view`, true);
        setFile(found);
        setSignature(asked);
        document.title = tabTitle(found.name);
      },
      (error: unknown) => live && (error instanceof ApiError && error.status === 404 ? setMissing(true) : fail(error)),
    );
    return () => {
      live = false;
    };
  }, [id, fail]);
  const position = signature?.signers?.findIndex((signer) => signer.me && signer.status === "PENDING") ?? -1;
  const mine = useMemo(
    () => (signature?.places.fields ?? []).filter((field) => field.signer === position).sort((a, b) => a.page - b.page || a.rect.y - b.rect.y || a.rect.x - b.rect.x),
    [signature, position],
  );
  const filled = (field: SignField) =>
    field.type === "date" || (field.type === "signature" ? mark !== null : field.type === "initials" ? initials !== null : field.type === "name" ? named && Boolean(name.trim()) : Boolean(texts[field.id]?.trim()));
  const left = mine.filter((field) => !filled(field));
  /** Brings a field to the middle of the window, where the tag points at it. */
  const show = useCallback((field?: SignField) => {
    setAt(field?.id ?? null);
    const element = field && doc.current?.querySelector<HTMLElement>(`[data-field="${field.id}"]`);
    element?.scrollIntoView({ block: "center", behavior: "smooth" });
    element?.querySelector("input")?.focus({ preventScroll: true });
  }, []);
  const next = () => show(left.find((field) => field.id !== at) ?? left[0]);
  const press = (field: SignField) => {
    setAt(field.id);
    if (field.type === "name" && name.trim() && mark) return setNamed(true);
    setAdopting(field);
  };
  const adopt = (whole: string, taken: Mark) => {
    const field = adopting;
    setAdopting(null);
    setName(whole);
    setNamed(true);
    if (field?.type === "initials") setInitials(taken);
    else {
      setMark(taken);
      // Initials go with the signature until they are drawn on their own.
      if (!initials && mine.some((each) => each.type === "initials")) setInitials({ text: initialsOf(whole) });
    }
  };
  const done = () => {
    if (left.length) return next();
    openDialog(
      <DoneDialog
        name={name.trim()}
        address={about.user.emailAddress}
        onYes={async () => {
          await signaturesApi.sign(id, { name: name.trim(), signature: mark ?? undefined, initials: initials ?? undefined, texts });
          closeDialog();
          go(`/drive/file/d/${id}/view`, true);
        }}
      />,
    );
  };
  if (missing) return <AccessNeeded id={id} />;
  const pointed = mine.find((field) => field.id === at);
  const tag = pointed ?? mine[0];
  const tagBox = tag && boxes.find((each) => each.page === tag.page);
  return (
    <div className={`preview alone signing${details ? " with-details" : ""}`}>
      {signature && (
        <SignatureBand
          signature={signature} onChange={(now) => (setSignature(now), go(`/drive/file/d/${id}/view`, true))}
          onDone={done} doneReady={!left.length} onDetails={() => setDetails(true)} open={details}
        />
      )}
      <div className="sign-head">
        {file && <KindIcon kind={shownKind(file)} size={24} />}
        <h1>{file?.name ?? ""}</h1>
        {file && <Icon name="lock" size={18} label={t("keep.lockedMark")} />}
        <span className="grow" />
        {file && file.capabilities?.canDownload !== false && (
          <button className="icon-button on-dark" aria-label={t("preview.download")} title={t("preview.download")} onClick={() => void actions.download([file])}>
            <Icon name="download" size={20} />
          </button>
        )}
        {file && <Split primary label={t("menu.share")} icon={<Icon name="people" size={18} />} sign={<Icon name="share" size={20} />}
          items={quick.items} moreLabel={t("preview.quickShare")} onClick={() => actions.share(file)} />}
      </div>
      <div className="pv-body">
        <div className="pv-stage" ref={stage}>
          <div className="pv-ground">
            <div className="pv-doc" ref={doc}>
              {file && failed === null && <PdfView file={file} zoom={zoom} onDrawn={() => setDrawn((times) => times + 1)} onFailed={(failure) => setFailed(failure?.message ?? "")} onDocument={setPdf} />}
              {failed !== null && <p className="pv-waiting">{failed || t("preview.noPreview")}</p>}
              <div className="sign-layer filling">
                {mine.map((field) => {
                  const box = boxes.find((each) => each.page === field.page);
                  if (!box) return null;
                  const place = { left: box.left + field.rect.x * box.width, top: box.top + field.rect.y * box.height, width: field.rect.w * box.width, height: field.rect.h * box.height };
                  const type = t(`sign.type.${field.type}`);
                  const given = { signature: mark ?? undefined, initials: initials ?? undefined, texts, date: new Date().toLocaleDateString("sv") };
                  return (
                    <div key={field.id} data-field={field.id} className={`fill-field ${field.type}${filled(field) ? " filled" : ""}${field.id === at ? " at" : ""}`} style={place}>
                      {field.type === "date" ? (
                        <Given field={field} name={name} signed={given} box={box} />
                      ) : field.type === "text" ? (
                        <input
                          aria-label={field.label || type} placeholder={field.label || undefined} maxLength={1000} value={texts[field.id] ?? ""} style={{ fontSize: ((field.fontSize ?? 11) * box.width) / 595 }}
                          onFocus={() => setAt(field.id)} onChange={(event) => setTexts({ ...texts, [field.id]: event.target.value })}
                        />
                      ) : (
                        <button aria-label={filled(field) ? t("sign.changeField", { type }) : type} onClick={() => press(field)}>
                          {filled(field) ? <Given field={field} name={name} signed={given} box={box} /> : <><span>{t(field.type === "signature" ? "sign.giveSignature" : `sign.type.${field.type}`)}</span><Icon name="down" size={16} /></>}
                        </button>
                      )}
                    </div>
                  );
                })}
                {tag && tagBox && (
                  <button className={`sign-tag${pointed ? " going" : ""}`} style={{ top: tagBox.top + (tag.rect.y + tag.rect.h / 2) * tagBox.height, left: tagBox.left }} onClick={next}>
                    {!pointed ? t("sign.start") : left.length ? t(`sign.type.${pointed.type}`) : t("sign.allFilled")}
                  </button>
                )}
              </div>
            </div>
          </div>
        </div>
        {details && signature && <div className="pv-side"><SignatureDetails signature={signature} onChange={setSignature} onClose={() => setDetails(false)} /></div>}
      </div>
      {pages && (
        <div className="sign-pages" role="toolbar" aria-label={t("preview.toolbar")}>
          <button className="icon-button small on-dark" aria-label={t("preview.previousPage")} disabled={pages.at === 0} onClick={() => goPage(pages.at - 1)}><Icon name="up" size={18} /></button>
          <span>{pages.at + 1} / {pages.count}</span>
          <button className="icon-button small on-dark" aria-label={t("preview.nextPage")} disabled={pages.at >= pages.count - 1} onClick={() => goPage(pages.at + 1)}><Icon name="down" size={18} /></button>
          <i className="pv-rule" />
          <button className="icon-button small on-dark" aria-label={t("preview.zoomOut")} onClick={() => setZoom(nextZoom(zoom, -1, false))}><Icon name="zoomOut" size={18} /></button>
          <button className="icon-button small on-dark" aria-label={t("preview.zoomFit")} onClick={fitZoom}><Icon name="zoomReset" size={18} /></button>
          <button className="icon-button small on-dark" aria-label={t("preview.zoomIn")} onClick={() => setZoom(nextZoom(zoom, 1, false))}><Icon name="zoomIn" size={18} /></button>
        </div>
      )}
      {adopting && <AdoptDialog name={name} initials={adopting.type === "initials"} onAdopt={adopt} onClose={() => setAdopting(null)} />}
    </div>
  );
}

/** What is kept of the signer, before they give their signature. */
function DoneDialog({ name, address, onYes }: { name: string; address: string; onYes: () => Promise<void> }) {
  const { closeDialog, fail } = useDrive();
  const [busy, setBusy] = useState(false);
  const yes = () => {
    setBusy(true);
    onYes().catch((error: unknown) => (setBusy(false), fail(error)));
  };
  return (
    <Dialog
      title={t("sign.doneTitle")}
      actions={
        <>
          <button className="text-button" onClick={closeDialog}>{t("dialog.cancel")}</button>
          <button className="pill-button primary" disabled={busy} onClick={yes}>{t("sign.doneYes")}</button>
        </>
      }
    >
      <p className="dialog-text">{address ? t("sign.doneBody", { name, address }) : t("sign.doneBodyNoAddress", { name })}</p>
    </Dialog>
  );
}
