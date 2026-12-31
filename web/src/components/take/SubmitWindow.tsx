import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { askedPieces, askedText } from "../../../../shared-web/src/askedWords";
import { bringInErrorCodes, type Said, type TakeLinkSubmission } from "../../../../shared-web/src/bringInWire.generated";
import { copyText } from "../../../../shared-web/src/copyText";
import { fileOf, NotTaken, readLink, submissionOf, type TakeLinkMade } from "../../../../shared-web/src/takeLinkAsks";
import { AppSelect } from "@/components/AppSelect";
import { BringInFrame } from "@/components/bringIn/BringInFrame";
import { SaidLine } from "@/components/bringIn/SaidLine";
import { SHARED_USES } from "@/components/bringIn/sharedList";
import { CheckIcon, Copy, Download } from "@/icons/leafen";
import { triggerBrowserFileDownload } from "@/lib/browserFileDownload";
import { useAskedWords } from "@/lib/useAskedWords";
import frame from "@/components/bringIn/BringIn.module.css";
import styles from "./SubmitWindow.module.css";
import { agentWords, LICENSES, lineOf, LIST_REPOSITORY, pictureOf, PICTURES_MOST, textAt, type SubmittedPicture } from "./submission";

const OTHER = "other";
const KEPT = { revokeAfterMs: 60_000 };
type Fields = { use: string; words: string; license: string; named: string; repo: string };

/**
 * Asks for what a link gives to be reviewed for Leafen's list: what it is for,
 * a line on it, its license and the maker's repository go in, and everything to
 * put there comes out, first with what would keep it off. Leafen sends none of
 * it: an agent is handed the words, or the maker does it by hand.
 */
export function SubmitWindow({ linkId, onClose, returnFocus }: { linkId: string; onClose(): void; returnFocus?: HTMLElement | null }) {
  const { t } = useTranslation("sharedList");
  const [link, setLink] = useState<TakeLinkMade | null>(null);
  const [fields, setFields] = useState<Fields>({ use: "", words: "", license: LICENSES[0], named: "", repo: "" });
  const [pictures, setPictures] = useState<SubmittedPicture[]>([]);
  const [made, setMade] = useState<TakeLinkSubmission | null>(null);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState("");
  const live = useRef(true);
  useEffect(() => {
    live.current = true;
    return () => void (live.current = false);
  }, []);
  const why = (error: unknown) => {
    if (!(error instanceof NotTaken) || !error.said) return t("submit.failed");
    // What isn't as the list takes it is said for whoever fills in the window: the server's words are for an agent's.
    return error.code === bringInErrorCodes.linkInvalid ? t("submit.invalid") : error.said;
  };
  useEffect(() => {
    void readLink(linkId).then((read) => {
      if (!live.current) return;
      setLink(read);
      setFields((now) => ({ ...now, words: now.words || read.words }));
    }, (error: unknown) => live.current && setFailed(why(error)));
    // Read once, as the window opens.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [linkId]);
  const license = fields.license === OTHER ? fields.named.trim() : fields.license;
  const ready = Boolean(link && fields.use && fields.words.trim() && license && /^[^/\s]+\/[^/\s]+$|^(?:https:\/\/)?github\.com\/[^/\s]+\/[^/\s]+\/?$/u.test(fields.repo.trim()));
  const make = async () => {
    setBusy(true);
    setFailed("");
    try {
      const answer = await submissionOf(linkId, { use: fields.use, words: fields.words.trim(), license, repo: fields.repo.trim() });
      if (live.current) setMade(answer);
    } catch (error) {
      if (live.current) setFailed(why(error));
    }
    if (live.current) setBusy(false);
  };
  const shared = { title: t("submit.title"), onClose, returnFocus };
  if (made) return (
    <BringInFrame {...shared} step="submission" wide foot={
      <>
        <button type="button" className={frame.secondary} onClick={() => setMade(null)} data-submit-back="">{t("submit.back")}</button>
        <button type="button" className={frame.primary} onClick={onClose}>{t("submit.done")}</button>
      </>
    }><Submission linkId={linkId} made={made} pictures={pictures} /></BringInFrame>
  );
  return (
    <BringInFrame {...shared} step="submit" foot={
      <>
        {failed ? <p className={frame.failed} role="alert">{failed}</p> : busy ? <p className={frame.note} role="status">{t("submit.making")}</p> : null}
        <button type="button" className={frame.secondary} onClick={onClose}>{t("submit.cancel")}</button>
        <button type="button" className={frame.primary} disabled={busy || !ready} onClick={() => void make()} data-submit-make="">{t("submit.make")}</button>
      </>
    }>
      <SubmitFields fields={fields} pictures={pictures} busy={busy} onFields={(changed) => setFields((now) => ({ ...now, ...changed }))} onPictures={setPictures} />
    </BringInFrame>
  );
}

function Field({ name, about, children }: { name: string; about?: string; children: (id: string, describedBy: string | undefined) => ReactNode }) {
  const id = useId();
  return (
    <div className={styles.field}>
      <label htmlFor={id}>{name}</label>
      {children(id, about ? `${id}-about` : undefined)}
      {about ? <p id={`${id}-about`} className={frame.note}>{about}</p> : null}
    </div>
  );
}

function SubmitFields({ fields, pictures, busy, onFields, onPictures }: {
  fields: Fields; pictures: SubmittedPicture[]; busy: boolean; onFields(changed: Partial<Fields>): void; onPictures(pictures: SubmittedPicture[]): void;
}) {
  const { t } = useTranslation("sharedList");
  const [refused, setRefused] = useState("");
  const choose = async (files: File[]) => {
    let kept = pictures, not = "";
    for (const file of files) {
      const picture = kept.length < PICTURES_MOST ? await pictureOf(file) : null;
      if (picture) kept = [...kept, { name: `${kept.length + 1}.${picture.ending}`, file: picture.file, sha256: picture.sha256 }];
      else not = file.name;
    }
    onPictures(kept);
    setRefused(not ? t("submit.pictureNot", { name: not }) : "");
  };
  return (
    <div className={styles.fields}>
      <p className={frame.lead}>{t("submit.lead")}</p>
      <div className={styles.field}><span>{t("submit.use")}</span>
        <AppSelect value={fields.use} aria-label={t("submit.use")} placeholder={t("submit.useChoose")} disabled={busy} onChange={(event) => onFields({ use: event.target.value })} data-submit-use="">
          {SHARED_USES.map((use) => <option key={use} value={use}>{t(`uses.${use}`)}</option>)}
        </AppSelect></div>
      <Field name={t("submit.words")}>{(id) => (
        <textarea id={id} className={styles.words} rows={3} maxLength={2_000} dir="auto" value={fields.words} placeholder={t("submit.wordsHint")} disabled={busy}
          onChange={(event) => onFields({ words: event.target.value })} data-submit-words="" />)}</Field>
      <div className={styles.field}><span>{t("submit.license")}</span>
        <AppSelect value={fields.license} aria-label={t("submit.license")} disabled={busy} onChange={(event) => onFields({ license: event.target.value })} data-submit-license="">
          {[...LICENSES, OTHER].map((name) => <option key={name} value={name}>{t(`submit.licenses.${name}`)}</option>)}
        </AppSelect>
        {fields.license === OTHER ? <input className={frame.field} dir="ltr" value={fields.named} aria-label={t("submit.licenseName")} placeholder={t("submit.licenseHint")} spellCheck={false} disabled={busy}
          onChange={(event) => onFields({ named: event.target.value })} data-submit-license-name="" /> : null}</div>
      <Field name={t("submit.repo")} about={t("submit.repoAbout")}>{(id, describedBy) => (
        <input id={id} className={frame.field} dir="ltr" value={fields.repo} aria-describedby={describedBy} placeholder={t("submit.repoHint")} autoCapitalize="none" autoComplete="off" spellCheck={false} disabled={busy}
          onChange={(event) => onFields({ repo: event.target.value })} data-submit-repo="" />)}</Field>
      <Field name={t("submit.pictures")} about={t("submit.picturesAbout")}>{(id, describedBy) => (
        <>
          {pictures.length ? <ul className={styles.pictures}>{pictures.map(({ name, file }, at) => (
            <li key={name}><span dir="auto">{file.name}</span>
              <button type="button" className={frame.inline} disabled={busy} aria-label={t("submit.pictureOut", { name: file.name })}
                onClick={() => onPictures(pictures.filter((_, other) => other !== at).map((one, place) => ({ ...one, name: `${place + 1}.${one.name.split(".").pop()}` })))}>×</button></li>
          ))}</ul> : null}
          <label className={styles.choose} data-off={busy || pictures.length >= PICTURES_MOST || undefined}>{t("submit.picturesAdd")}
            <input id={id} type="file" multiple accept="image/png,image/jpeg,image/webp" aria-describedby={describedBy} disabled={busy || pictures.length >= PICTURES_MOST} data-submit-pictures=""
              onChange={(event) => { void choose(Array.from(event.currentTarget.files ?? [])); event.currentTarget.value = ""; }} /></label>
          {refused ? <p className={frame.failed} role="alert">{refused}</p> : null}
        </>)}</Field>
    </div>
  );
}

/** A button that copies, and says so for a moment. */
function CopyButton({ label, text, main = false, name }: { label: string; text: () => string; main?: boolean; name: string }) {
  const { t } = useTranslation("sharedList");
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (!copied) return undefined;
    const timer = window.setTimeout(() => setCopied(false), 2_000);
    return () => window.clearTimeout(timer);
  }, [copied]);
  return (
    <button type="button" className={main ? frame.primary : frame.quiet} onClick={() => void copyText(text()).then((done) => done && setCopied(true))} data-submit-copy={name}>
      {copied ? <CheckIcon size="small" aria-hidden="true" /> : <Copy size="small" aria-hidden="true" />}{copied ? t("submit.copied") : label}</button>
  );
}

function Submission({ linkId, made, pictures }: { linkId: string; made: TakeLinkSubmission; pictures: SubmittedPicture[] }) {
  const { t } = useTranslation("sharedList");
  const words = useAskedWords();
  const [failed, setFailed] = useState("");
  const said = (one: Said) => { const pieces = askedPieces(one, words); return pieces ? askedText(pieces) : one.text; };
  const download = async () => {
    setFailed("");
    try {
      // The file that is asked for, by its digest: what the link gives by now may be another.
      await triggerBrowserFileDownload(await fileOf(linkId, made.share.sha256), made.share.name, KEPT);
    } catch {
      setFailed(t("submit.changed"));
    }
  };
  const put = (path: string) => <CopyButton key={path} name={path} label={t("submit.text", { name: path })} text={() => textAt(made, `repository/${path}`)} />;
  const file = <button type="button" className={frame.quiet} onClick={() => void download()} data-submit-file=""><Download size="small" aria-hidden="true" />{t("submit.file", { name: made.share.name })}</button>;
  // What each step takes, beside it.
  const tools: Record<string, ReactNode> = {
    files: <>{["README.md", "LICENSE"].map(put)}{pictures.map(({ name, file: picture }) => (
      <button key={name} type="button" className={frame.quiet} onClick={() => void triggerBrowserFileDownload(picture, name, KEPT)}><Download size="small" aria-hidden="true" />{t("submit.download", { name })}</button>))}</>,
    release: file,
    ask: <><CopyButton name="line" label={t("submit.line")} text={() => lineOf(made, pictures)} /><CopyButton name="pull" label={t("submit.pull")} text={() => textAt(made, "list/pull-request.md")} />
      <a className={styles.link} href={`https://github.com/${LIST_REPOSITORY}`} target="_blank" rel="noopener noreferrer" dir="ltr">{LIST_REPOSITORY}</a></>,
  };
  return (
    <div className={styles.made} data-submission="">
      {made.problems.length ? (
        <div className={styles.problems} role="status" data-submit-problems={made.problems.length}>
          <strong>{t("submit.problems", { count: made.problems.length })}</strong>
          <ul>{made.problems.map((problem, at) => <li key={at} data-submit-problem={problem.code}><SaidLine said={problem} /></li>)}</ul>
        </div>
      ) : <p className={frame.note} role="status" data-submit-problems={0}>{t("submit.clean")}</p>}
      <p className={frame.note}>{t("submit.one")}</p>
      <section className={styles.way}>
        <h3>{t("submit.agent")}</h3>
        <p className={frame.note}>{t("submit.agentAbout")}</p>
        <div className={styles.tools}><CopyButton main name="agent" label={t("submit.agentCopy")} text={() => agentWords(made, pictures, made.steps.map(said), t)} />{file}</div>
      </section>
      <section className={styles.way}>
        <h3>{t("submit.hand")}</h3>
        <ol className={styles.steps}>{made.steps.map((step) => (
          <li key={step.code} data-submit-step={step.code}><span><SaidLine said={step} /></span><div className={styles.tools}>{tools[step.code]}</div></li>
        ))}</ol>
      </section>
      {failed ? <p className={frame.failed} role="alert">{failed}</p> : null}
    </div>
  );
}
