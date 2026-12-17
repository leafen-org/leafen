// "새 리스트": an empty one, one from a template — ours or one someone here
// made — or one read from a CSV file.
import { useRef, useState } from "react";

import { acted } from "./act";
import { Over } from "./Confirm";
import { GivenPick } from "./GivenPick";
import * as I from "./icons";
import { schemaOf, TEMPLATES } from "./list/templates";
import { broadcast } from "./liveBus";
import type { Words } from "./words";

const open = (id: unknown) => broadcast({ type: "open_list", file: String(id) });

export function NewList(props: { t: Words; names: Record<string, string> }) {
  const { t } = props;
  const [menu, setMenu] = useState(false);
  const [what, setWhat] = useState<"" | "templates" | "own">("");
  const file = useRef<HTMLInputElement>(null);
  const make = async (args: Record<string, string>) => {
    setWhat("");
    const answer = await acted("slackLists.create", args);
    if (answer.ok) open(answer.list_id);
  };
  const read = async (from: File | undefined) => {
    if (!from) return;
    const answer = await acted("slackLists.import", { name: from.name.replace(/\.csv$/i, "") || t("untitledList"), csv: await from.text() });
    if (answer.ok) open(answer.list_id);
  };
  return (
    <span className="m-menu-holder">
      <button type="button" className="m-green" aria-expanded={menu} onClick={() => setMenu(!menu)}><I.Plus size={14} /> {t("newList")}</button>
      {menu && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={() => setMenu(false)} />
          <div className="m-menu" role="menu">
            <button type="button" role="menuitem" onClick={() => (setMenu(false), void make({ name: t("untitledList"), todo_mode: "true", empty_items: "3" }))}><I.ListTable size={16} /> <span>{t("newList")}</span></button>
            <button type="button" role="menuitem" onClick={() => (setMenu(false), setWhat("templates"))}><I.Copy size={16} /> <span>{t("startFromTemplate")}</span></button>
            <button type="button" role="menuitem" onClick={() => (setMenu(false), file.current?.click())}><I.Upload size={16} /> <span>{t("importCsv")}</span></button>
          </div>
        </>
      )}
      <input ref={file} type="file" accept=".csv,text/csv" hidden onChange={(event) => (void read(event.target.files?.[0]), (event.target.value = ""))} />
      {what === "templates" && (
        <Over onClose={() => setWhat("")}>
          <div className="m-modal m-list-templates" role="dialog" aria-label={t("startFromTemplate")} onClick={(event) => event.stopPropagation()}>
            <div className="m-dialog-head">
              <h2>{t("startFromTemplate")}</h2>
              <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => setWhat("")}><I.Close size={18} /></button>
            </div>
            <div className="m-list-template-cards">
              {TEMPLATES.map((one) => (
                <button key={one.key} type="button" onClick={() => void make({ name: t(one.title), todo_mode: "true", schema: schemaOf(t, one.fields) })}>
                  <strong>{t(one.title)}</strong>
                  <small>{t(one.about)}</small>
                </button>
              ))}
            </div>
            <button type="button" className="m-plain" onClick={() => setWhat("own")}>{t("templatesHere")}</button>
          </div>
        </Over>
      )}
      {what === "own" && <GivenPick
        t={t}
        names={props.names}
        kind="list"
        templates
        title={t("templatesHere")}
        onClose={() => setWhat("")}
        onPick={(id) => void make({ copy_from_list_id: id, include_copied_list_records: "true" })}
      />}
    </span>
  );
}
