// An app's manifest on its App Manifest page: in JSON or YAML, copied or
// downloaded whole, and changed in place — the server reads either, and says as
// it is written what keeps it from being saved and what it warns of
// (../ManifestLint.tsx).
import { useState } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import { sayWhy } from "../../act";
import { callMethod } from "../../api";
import type { ManifestProblems } from "../../appsWire.generated";
import { GuideLink } from "../../guide";
import * as I from "../../icons";
import { saveAsFile } from "../../saveAsFile";
import { ManifestEditor, ManifestKinds } from "../ManifestEditor";
import { FixErrors, LintList, useManifestLint } from "../ManifestLint";
import { written, type WrittenIn } from "../manifestWords";
import type { Problem } from "../model";
import { savedWord, type PageProps } from "./parts";

export function ManifestPage(props: PageProps) {
  const { t, app, say } = props;
  const [kind, setKind] = useState<WrittenIn>("json");
  const now = written(app.manifest, kind);
  const [words, setWords] = useState(now);
  const [problems, setProblems] = useState<Problem[]>([]);
  const [going, setGoing] = useState(false);
  const [copied, setCopied] = useState(false);
  // Turned into the other of the two, what is written here goes with it.
  const turn = (next: string, as: WrittenIn) => {
    setKind(as);
    setWords(words === now ? written(app.manifest, as) : next);
    setProblems([]);
  };
  const save = async () => {
    setGoing(true);
    setProblems([]);
    const answer = await callMethod("apps.manifest.update", { app_id: app.id, manifest: words });
    setGoing(false);
    if (answer.ok) {
      say(t(savedWord(app, answer)));
      return void props.reload();
    }
    const found = (answer as Partial<ManifestProblems>).errors ?? [];
    setProblems(found);
    if (found.length === 0) sayWhy(answer.error);
  };
  const download = () => saveAsFile(`manifest.${kind}`, words, kind === "json" ? "application/json" : "application/yaml");
  // What the editor says as it is written; what saving was refused for, after.
  const lint = useManifestLint({ app_id: app.id }, words, words === now);
  const errors = problems.length ? problems : lint.errors;
  return (
    <div className="m-app-parts">
      <div className="m-app-part-head">
        <p className="m-dim">{t("appManifestEditHelp")}</p>
        <button type="button" className="m-green" disabled={going || words === now || errors.length > 0} onClick={() => void save()}>{t("appSaveChanges")}</button>
      </div>
      <FixErrors t={t} words={words} errors={errors} />
      <div className="m-app-manifest-bar">
        <ManifestKinds t={t} words={words} wrong={errors.length > 0} onTurn={turn} />
        <span className="m-app-buttons">
          <GuideLink to="apps-and-bots">{t("appManifestExample")}</GuideLink>
          <button type="button" className="m-plain m-small" onClick={() => void copyText(words).then(setCopied)}>{copied ? <I.Check size={14} /> : <I.Copy size={14} />} {t("appManifestCopy")}</button>
          <button type="button" className="m-plain m-small" onClick={download}><I.ArrowDown size={14} /> {t("appManifestDownload")}</button>
        </span>
      </div>
      <ManifestEditor tall label={t("appManifest")} words={words} problems={errors} onChange={(next) => (setWords(next), setProblems([]))} />
      <LintList errors={errors} warnings={lint.warnings} words={words} />
      <div className="m-app-buttons">
        <button type="button" className="m-plain" disabled={words === now} onClick={() => setWords(now)}>{t("appUndoEdits")}</button>
      </div>
    </div>
  );
}
