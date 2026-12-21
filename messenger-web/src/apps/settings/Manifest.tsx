// An app's manifest as Slack's App Manifest page shows it: in JSON or YAML,
// copied or downloaded whole, and changed in place — the server reads either.
import { useState } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import { sayWhy } from "../../act";
import { callMethod } from "../../api";
import { GuideLink } from "../../guide";
import * as I from "../../icons";
import { saveAsFile } from "../../saveAsFile";
import type { Problem } from "../model";
import { Problems } from "../NewApp";
import { savedWord, type PageProps } from "./parts";

/** A plain value as YAML writes it: quoted where it would read as another. */
function scalar(value: unknown): string {
  if (typeof value === "string") {
    const plain = /^[A-Za-z_/][\w ./#:@-]*$/.test(value) && !/^(true|false|null|yes|no|on|off|~)$/i.test(value) && !/: |#|:$/.test(value) && value.trim() === value;
    return plain ? value : JSON.stringify(value);
  }
  return value === null || value === undefined ? "null" : String(value);
}

/** A manifest written as YAML, as Slack's page shows it. */
export function toYaml(value: unknown, depth = 0): string {
  const pad = "  ".repeat(depth);
  if (Array.isArray(value)) {
    if (value.length === 0) return " []";
    return value.map((one) => {
      if (one && typeof one === "object") {
        const inner = toYaml(one, depth + 1).replace(/^\n/, "");
        return `\n${pad}- ${inner.trimStart()}`;
      }
      return `\n${pad}- ${scalar(one)}`;
    }).join("");
  }
  if (value && typeof value === "object") {
    const entries = Object.entries(value as Record<string, unknown>).filter(([, one]) => one !== undefined);
    if (entries.length === 0) return " {}";
    return entries.map(([key, one]) => (one && typeof one === "object" ? `\n${pad}${scalar(key)}:${toYaml(one, depth + 1)}` : `\n${pad}${scalar(key)}: ${scalar(one)}`)).join("");
  }
  return ` ${scalar(value)}`;
}

export function ManifestPage(props: PageProps) {
  const { t, app, say } = props;
  const [kind, setKind] = useState<"json" | "yaml">("json");
  const written = (as: "json" | "yaml") => (as === "json" ? JSON.stringify(app.manifest, null, 4) : `${toYaml(app.manifest).replace(/^\n/, "")}\n`);
  const now = written(kind);
  const [words, setWords] = useState(now);
  const [problems, setProblems] = useState<Problem[]>([]);
  const [going, setGoing] = useState(false);
  const [copied, setCopied] = useState(false);
  const switchTo = (as: "json" | "yaml") => {
    if (as === kind) return;
    setKind(as);
    setWords(written(as));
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
    const found = ((answer as Record<string, unknown>).errors as Problem[]) ?? [];
    setProblems(found);
    if (found.length === 0) sayWhy(answer.error);
  };
  const download = () => saveAsFile(`manifest.${kind}`, words, kind === "json" ? "application/json" : "application/yaml");
  return (
    <div className="m-app-parts">
      <div className="m-app-part-head">
        <p className="m-dim">{t("appManifestEditHelp")}</p>
        <button type="button" className="m-green" disabled={going || words === now} onClick={() => void save()}>{t("appSaveChanges")}</button>
      </div>
      <div className="m-app-manifest-bar">
        <div className="m-tabs" role="tablist">
          <button type="button" role="tab" aria-selected={kind === "json"} onClick={() => switchTo("json")}>JSON</button>
          <button type="button" role="tab" aria-selected={kind === "yaml"} onClick={() => switchTo("yaml")}>YAML</button>
        </div>
        <span className="m-app-buttons">
          <GuideLink to="apps-and-bots">{t("appManifestExample")}</GuideLink>
          <button type="button" className="m-plain m-small" onClick={() => void copyText(words).then(setCopied)}>{copied ? <I.Check size={14} /> : <I.Copy size={14} />} {t("appManifestCopy")}</button>
          <button type="button" className="m-plain m-small" onClick={download}><I.ArrowDown size={14} /> {t("appManifestDownload")}</button>
        </span>
      </div>
      <textarea className="m-app-manifest" aria-label={t("appManifest")} spellCheck={false} rows={28} value={words} onChange={(event) => setWords(event.target.value)} />
      <Problems problems={problems} />
      <div className="m-app-buttons">
        <button type="button" className="m-plain" disabled={words === now} onClick={() => setWords(now)}>{t("appUndoEdits")}</button>
      </div>
    </div>
  );
}
