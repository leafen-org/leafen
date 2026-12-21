// "새 리스트": an empty one, one from a template — ours or one someone here
// made, in Slack's gallery (TemplateGallery.tsx) — or one read from a CSV
// file. Over all the files it is Slack's "+ 새 기능": a canvas or a list, the
// templates of each, and a CSV file.
import { useRef, useState } from "react";

import { acted } from "./act";
import { useFrontline } from "./guest";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { CanvasTemplates, ListTemplates } from "./TemplateGallery";
import type { Word, Words } from "./words";

const open = (id: unknown) => broadcast({ type: "open_list", file: String(id) });

export function NewList(props: { t: Words; names: Record<string, string>; all?: boolean }) {
  const { t } = props;
  const [menu, setMenu] = useState(false);
  const [what, setWhat] = useState<"" | "templates" | "canvases">("");
  const file = useRef<HTMLInputElement>(null);
  const frontline = useFrontline();
  const make = async (args: Record<string, string>) => {
    setWhat("");
    const answer = await acted("slackLists.create", args);
    if (answer.ok) open(answer.list_id);
  };
  const canvas = async (method: string, args: Record<string, string> = {}) => {
    setWhat("");
    const answer = await acted(method, args);
    if (answer.ok) broadcast({ type: "open_canvas", file: String(answer.canvas_id) });
  };
  const line = (word: Word, run: () => void, Icon?: typeof I.Plus) => (
    <button type="button" role="menuitem" onClick={() => (setMenu(false), run())}>{Icon && <Icon size={16} />} <span>{t(word)}</span></button>
  );
  const empty = () => void make({ name: t("untitledList"), todo_mode: "true", empty_items: "3" });
  const read = async (from: File | undefined) => {
    if (!from) return;
    const answer = await acted("slackLists.import", { name: from.name.replace(/\.csv$/i, "") || t("untitledList"), csv: await from.text() });
    if (answer.ok) open(answer.list_id);
  };
  // A frontline member makes no canvas or list (guest.ts).
  if (frontline) return null;
  return (
    <span className="m-menu-holder">
      <button type="button" className="m-green" aria-expanded={menu} onClick={() => setMenu(!menu)}><I.Plus size={14} /> {t(props.all ? "newThing" : "newList")}</button>
      {menu && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={() => setMenu(false)} />
          <div className="m-menu" role="menu">
            {props.all ? (
              <>
                {line("newCanvas", () => void canvas("canvases.create"))}
                {line("newList", empty)}
                <div className="m-menu-line" role="separator" />
                <div className="m-menu-group">{t("templatesWord")}</div>
                {line("canvasTemplates", () => setWhat("canvases"))}
                {line("listTemplates", () => setWhat("templates"))}
                <div className="m-menu-line" role="separator" />
                {line("importCsvToList", () => file.current?.click())}
              </>
            ) : (
              <>
                {line("newList", empty, I.ListTable)}
                {line("startFromTemplate", () => setWhat("templates"), I.Copy)}
                {line("importCsv", () => file.current?.click(), I.Upload)}
              </>
            )}
          </div>
        </>
      )}
      <input ref={file} type="file" accept=".csv,text/csv" hidden onChange={(event) => (void read(event.target.files?.[0]), (event.target.value = ""))} />
      {what === "templates" && <ListTemplates t={t} names={props.names} onClose={() => setWhat("")} onPick={(args) => void make(args)} />}
      {what === "canvases" && <CanvasTemplates t={t} names={props.names} onClose={() => setWhat("")} onPick={(id) => void canvas("canvases.copy", { canvas_id: id })} />}
    </span>
  );
}
