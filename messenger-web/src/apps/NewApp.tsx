// Making an app: of a name, or of a manifest as Slack's apps have — pasted
// as it is, in JSON or YAML.
import { useState } from "react";

import { Over } from "../Confirm";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import type { Words } from "../words";
import { firstManifest, makeApp, type Problem } from "./model";

export function Problems({ problems }: { problems: Problem[] }) {
  if (problems.length === 0) return null;
  return <ul className="m-app-problems" role="alert">{problems.map((one, at) => <li key={at}>{one.pointer && <code>{one.pointer}</code>} {one.message}</li>)}</ul>;
}

export function NewApp({ t, onClose, onMade }: { t: Words; onClose: () => void; onMade: (id: string) => void }) {
  const [from, setFrom] = useState<"name" | "manifest">("name");
  const [name, setName] = useState("");
  const [manifest, setManifest] = useState("");
  const [going, setGoing] = useState(false);
  const [why, setWhy] = useState("");
  const [problems, setProblems] = useState<Problem[]>([]);
  const ready = from === "name" ? name.trim() : manifest.trim();
  const make = async () => {
    setGoing(true);
    setWhy("");
    setProblems([]);
    const made = await makeApp(from === "name" ? JSON.stringify(firstManifest(name.trim())) : manifest);
    setGoing(false);
    if ("id" in made) return onMade(made.id);
    setProblems(made.problems);
    if (made.problems.length === 0) setWhy(whyWords(t, made.why));
  };
  return (
    <Over onClose={onClose}>
      <form className="m-modal m-app-new" role="dialog" aria-label={t("appNew")} onClick={(event) => event.stopPropagation()} onSubmit={(event) => (event.preventDefault(), void make())}>
        <div className="m-dialog-head">
          <h2>{t("appNew")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-tabs" role="tablist">
          <button type="button" role="tab" aria-selected={from === "name"} onClick={() => setFrom("name")}>{t("appFromName")}</button>
          <button type="button" role="tab" aria-selected={from === "manifest"} onClick={() => setFrom("manifest")}>{t("appFromManifest")}</button>
        </div>
        {from === "name" ? (
          <label className="m-app-field"><span>{t("appNameWord")}</span><input autoFocus maxLength={35} value={name} onChange={(event) => setName(event.target.value)} /></label>
        ) : (
          <label className="m-app-field"><span>{t("appManifestHelp")}</span><textarea autoFocus className="m-app-manifest" spellCheck={false} rows={14} value={manifest} onChange={(event) => setManifest(event.target.value)} /></label>
        )}
        <Problems problems={problems} />
        {why && <p className="m-kit-wrong" role="alert">{why}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={!ready || going}>{t("appMake")}</button>
        </div>
      </form>
    </Over>
  );
}
