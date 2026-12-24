// Bringing messages in from anywhere, as a file of lines: what a line has,
// the file, and the sign between its columns.
import { useRef, useState } from "react";

import * as I from "../icons";
import { AdminHead, type AdminShared } from "./AdminPage";
import "./importWays.css";

// What a file looks like: never translated, it is what the server reads.
const SAMPLE = `"1357559471","random","myles","Is it \\"lunch\\" yet?"
"1357559472","random","ada","Nearly:
ten more minutes"`;

export function ImportLines({ t, going, give, onBack }: AdminShared & { going: boolean; give: (file: File, args: Record<string, string>) => Promise<string>; onBack: () => void }) {
  const [file, setFile] = useState<File | null>(null);
  const [sign, setSign] = useState(",");
  const [why, setWhy] = useState("");
  const choose = useRef<HTMLInputElement>(null);
  return (
    <>
      <AdminHead title={t("importFromLines")} help={t("importLinesHelp")}>
        <button type="button" className="m-plain" onClick={onBack}>{t("kitBack")}</button>
      </AdminHead>
      <ul className="m-import-rules">
        <li>{t("importLinesRow")}</li>
        <li>{t("importLinesColumns")}</li>
        <li>{t("importLinesQuotes")}</li>
      </ul>
      <pre className="m-import-sample" dir="ltr">{SAMPLE}</pre>
      <form className="m-import-file" onSubmit={(event) => (event.preventDefault(), file && void give(file, { kind: "csv", delimiter: sign }).then(setWhy))}>
        <div className="m-wf-field">
          <span>{t("importLinesFile")}</span>
          <span className="m-import-chosen">
            <button type="button" className="m-plain" onClick={() => choose.current?.click()}>{t("importLinesChoose")}</button>
            <span className={file ? undefined : "m-dim"}><bdi>{file?.name ?? t("importLinesNone")}</bdi></span>
          </span>
          <input ref={choose} type="file" accept=".csv,.tsv,.txt,text/csv,text/plain" hidden aria-label={t("importLinesFile")}
            onChange={(event) => (setFile(event.target.files?.[0] ?? null), setWhy(""), (event.target.value = ""))} />
        </div>
        <label className="m-wf-field"><span>{t("importLinesSign")}</span>
          <select value={sign} onChange={(event) => setSign(event.target.value)}>
            <option value=",">{t("importSignComma")} ( , )</option><option value=";">{t("importSignSemicolon")} ( ; )</option>
            <option value={"\\t"}>{t("importSignTab")}</option><option value="|">{t("importSignBar")} ( | )</option>
          </select>
        </label>
        {why && <p className="m-kit-wrong" role="alert">{why}</p>}
        <button type="submit" className="m-green" disabled={!file || going} aria-busy={going || undefined}><I.Upload size={16} /> {t(going ? "importLooking" : "importLinesGive")}</button>
      </form>
    </>
  );
}
