// Insert › Templates › More and Insert › Table › Templates › More, as the
// original's side sheet: its building blocks by kind, one kind open at a
// time, each put in where the caret is by Insert. The original's AI summary,
// email and calendar drafts and survey are left out as in the menus
// (wordBlocks.ts, tableTemplates.ts).
import { useState } from "react";
import { CaretDownIcon, CaretRightIcon, CloseIcon } from "@leafen/shared-web/icons";
import { t, type MessageKey } from "./i18n";
import { codeBlock, meetingNotes } from "./menus/wordBlocks";
import { putTemplate, templates, type TemplateName } from "./menus/tableTemplates";
import type { Do, Doing } from "./menus/types";
import "./templates-panel.css";

type Engine = (command: string, params?: object) => Promise<unknown>;
type Item = { label: MessageKey; do?: Do };

const table = (name: TemplateName): Item => ({ label: templates[name].label, do: putTemplate(templates[name]) });
const meeting: Item = { label: "block.meeting", do: meetingNotes };
const kinds: [MessageKey, Item[]][] = [
  ["templates.suggested", [meeting]],
  ["templates.meetings", [meeting, table("decisions"), table("detailed")]],
  ["templates.projects", [table("review"), table("directory"), table("assignments"), table("assets"), table("roadmap"), table("launches")]],
  ["templates.contacts", [table("contacts"), table("applicants"), table("sales")]],
  ["templates.coding", [{ label: "block.code", do: codeBlock(null) }]],
  ["templates.custom", [{ label: "block.custom" }]],
];

export function TemplatesPanel({ one, ran, onRefused, onClose }: {
  /** The engine for one template put in, undone at once (oneUndo.ts). */
  one: () => Engine;
  ran: () => void;
  /** Says why the engine wouldn't do what was pressed for. */
  onRefused: (error: unknown) => void;
  onClose: () => void;
}) {
  const [open, setOpen] = useState<MessageKey | null>(kinds[0][0]);
  const put = async (act: Do) => {
    const engine = one();
    await Promise.resolve(act({ run: (command: string, params?: object) => engine(command, params ?? {}) } as Doing)).catch(onRefused);
    ran();
  };
  return (
    <aside className="comments templates-panel" aria-label={t("templates.title")}>
      <div className="comments-head">
        <h2>{t("templates.title")}</h2>
        <button className="round small" aria-label={t("comments.close")} title={t("comments.close")} onClick={onClose}><CloseIcon /></button>
      </div>
      <p className="templates-lead"><strong>{t("templates.lead")}</strong>{t("templates.leadMore")}</p>
      {kinds.map(([kind, items]) => (
        <section key={kind} className="templates-kind">
          <button type="button" className="templates-kind-head" aria-expanded={open === kind} onClick={() => setOpen(open === kind ? null : kind)}>
            {open === kind ? <CaretDownIcon size={18} /> : <CaretRightIcon size={18} />}{t(kind)}
          </button>
          {open === kind && items.map((item) => (
            <div key={item.label} className={`templates-item${item.do ? "" : " off"}`}>
              <span>{t(item.label)}</span>
              {item.do && <button type="button" className="templates-insert" onClick={() => void put(item.do!)}>{t("ask.insert")}</button>}
            </div>
          ))}
        </section>
      ))}
    </aside>
  );
}
