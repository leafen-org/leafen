// The organization's own detectors, which the data protection rules look
// for: regular expressions, tried on a text before they are kept, and lists
// of words.
import { useCallback, useEffect, useState } from "react";
import { typedValues } from "@leafen/shared-web/typedValues";
import { Dialog } from "../../dialogs/Dialog";
import { formatWhen } from "../../format";
import { t } from "../../i18n";
import { Crumbs } from "../parts";
import { failed, type Notify, type ScreenProps } from "../useAdmin";
import { protectionApi, type Detector } from "./protectionApi";
import "./protection.css";
import { listed } from "../../i18n/joined";

const fresh = (words: boolean): Detector => ({ id: "", displayName: "", description: "", ...(words ? { words: [] } : { regularExpression: "" }) });

export function Detectors({ notify }: ScreenProps) {
  const [list, setList] = useState<Detector[] | null>(null);
  const [editing, setEditing] = useState<Detector | null>(null);
  const load = useCallback(() => void protectionApi.detectors().then(setList, failed(notify)), []);
  useEffect(load, [load]);
  const done = () => {
    setEditing(null);
    load();
  };
  return (
    <>
      <Crumbs steps={[{ name: t("admin.nav.security") }, { path: "dataprotection", name: t("dlp.title") }, { name: t("dlp.detectors") }]} />
      <div className="ac-page">
        <section className="ac-box ac-list">
          <header className="ac-list-head">
            <h2>{t("dlp.detectors")}</h2>
            <button className="ac-link" onClick={() => setEditing(fresh(false))}>{t("dlp.addExpression")}</button>
            <button className="ac-link" onClick={() => setEditing(fresh(true))}>{t("dlp.addWordList")}</button>
          </header>
          <table className="ac-table">
            <thead><tr><th>{t("admin.thingName")}</th><th>{t("admin.driveLog.type")}</th><th>{t("admin.unit.description")}</th><th>{t("dlp.changed")}</th><th /></tr></thead>
            <tbody>
              {list?.length === 0 && <tr><td colSpan={5} className="muted">{t("dlp.noDetectors")}</td></tr>}
              {list?.map((each) => (
                <tr key={each.id} className="ac-opens" onClick={() => setEditing(each)}>
                  <td><button className="ac-link">{each.displayName}</button></td>
                  <td>{t(each.words ? "dlp.wordList" : "dlp.expression")}</td>
                  <td data-own-words>{each.description}</td>
                  <td>{each.updateTime && formatWhen(each.updateTime)}</td>
                  <td className="ac-row-acts" onClick={(event) => event.stopPropagation()}>
                    <button className="text-button" onClick={() => void protectionApi.removeDetector(each.id).then(() => (notify(t("dlp.detectorRemoved")), load()), failed(notify, { conflict: "dlp.detectorInUse" }))}>{t("admin.delete")}</button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      </div>
      {editing && <DetectorDialog key={editing.id} detector={editing} close={() => setEditing(null)} done={done} notify={notify} />}
    </>
  );
}

function DetectorDialog({ detector: given, close, done, notify }: { detector: Detector; close: () => void; done: () => void; notify: Notify }) {
  const [detector, setDetector] = useState(given);
  const [words, setWords] = useState(given.words?.join("\n") ?? "");
  const [sample, setSample] = useState("");
  const [tried, setTried] = useState("");
  const set = (part: Partial<Detector>) => setDetector({ ...detector, ...part });
  const typed = typedValues(words);
  const kept = given.words ? { ...detector, words: typed } : detector;
  const whole = detector.displayName.trim() && (given.words ? typed.length > 0 : detector.regularExpression?.trim());
  const tryIt = () => void protectionApi.test(detector.regularExpression ?? "", sample).then(
    // Found is null where nothing is: a count says which.
    ({ count, found }) => setTried(count ? t("dlp.tryFound", { count, found: listed(found!) }) : t("dlp.tryNone")), failed(notify, { invalid: "dlp.badExpression" }));
  return (
    <Dialog title={t(given.id ? "dlp.editDetector" : given.words ? "dlp.addWordList" : "dlp.addExpression")} onClose={close} actions={
      <>
        <button className="text-button" onClick={close}>{t("admin.cancel")}</button>
        <button className="text-button primary" disabled={!whole} onClick={() => void protectionApi.saveDetector(kept).then(() => (notify(t("admin.saved")), done()), failed(notify, { invalid: given.words ? "dlp.badWords" : "dlp.badExpression" }))}>
          {t(given.id ? "admin.save" : "admin.unit.make")}
        </button>
      </>
    }>
      <div className="ac-form">
        <label>{t("admin.thingName")}<input autoFocus value={detector.displayName} maxLength={100} onChange={(event) => set({ displayName: event.target.value })} /></label>
        <label>{t("admin.unit.description")}<input value={detector.description} maxLength={1000} onChange={(event) => set({ description: event.target.value })} /></label>
        {given.words ? (
          <label>{t("dlp.words")}<textarea rows={6} value={words} onChange={(event) => setWords(event.target.value)} /><span className="ac-choice-body">{t("dlp.wordsBody")}</span></label>
        ) : (
          <>
            <label>{t("dlp.expression")}<textarea rows={2} spellCheck={false} className="dlp-code" value={detector.regularExpression} onChange={(event) => (set({ regularExpression: event.target.value }), setTried(""))} /></label>
            <label>{t("dlp.try")}<textarea rows={2} value={sample} placeholder={t("dlp.tryBody")} onChange={(event) => (setSample(event.target.value), setTried(""))} /></label>
            <p className="dlp-tried"><button className="text-button" disabled={!sample || !detector.regularExpression} onClick={tryIt}>{t("dlp.tryIt")}</button><span role="status">{tried}</span></p>
          </>
        )}
      </div>
    </Dialog>
  );
}
