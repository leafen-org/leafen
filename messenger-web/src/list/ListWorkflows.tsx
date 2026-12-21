// A list's "워크플로", as Slack's window: what workflows do for a list, and
// six to set up for it — due-date reminders to the people assigned, a
// summary of what falls due, a channel told of changed items, the reader
// told in their activity, a form that adds items, and one that tells a
// channel too. "설정" makes the workflow for this list and opens it in the
// builder, where what only its maker can say (which channel) is filled in;
// "자세히 알아보기" leads to the guide's workflows.
import { useState } from "react";

import { Over } from "../Confirm";
import { GuideLink } from "../guide";
import * as I from "../icons";
import type { Word, Words } from "../words";
import { newID, type Definition, type Step } from "../workflow/model";
import { useList } from "./Cell";
import { primaryOf, type Column } from "./model";

type Starter = { key: string; title: Word; about: Word; make: (t: Words, made: Made) => Definition };
type Made = { list: string; title: string; name: Column; me: string; column?: string };

const line = (...elements: unknown[]) => [{ type: "rich_text", elements: [{ type: "rich_text_section", elements }] }];
const words = (text: string) => ({ type: "text", text });
const value = (name: string, label: string) => ({ type: "variable", name, label });
const daily = () => ({ type: "schedule" as const, start: "", tz: Intl.DateTimeFormat().resolvedOptions().timeZone, every: "daily" });
// Changed items, or those whose field changed (a field's "필드가 변경되면 알림").
const changed = (made: Made) => ({ type: "list_item" as const, list: made.list, on: "updated", ...(made.column ? { column: made.column } : {}) });

// A form asking for an item's name, and the step adding it to the list.
function form(made: Made): Step[] {
  const question = newID("q");
  const asked: Step = { id: newID("s"), type: "form", inputs: { title: made.title, questions: [{ id: question, label: made.name.name, type: "text", required: true }] } };
  return [asked, { id: newID("s"), type: "list_add", inputs: { list: made.list, cells: { [made.name.id]: `{{${asked.id}.${question}}}` } } }];
}

const STARTERS: Starter[] = [
  {
    key: "remind", title: "listWfRemind", about: "listWfRemindAbout",
    make: (_, made) => ({ trigger: daily(), steps: [{ id: newID("s"), type: "list_due_remind", inputs: { list: made.list, days: "1" } }] }),
  },
  {
    key: "digest", title: "listWfDigest", about: "listWfDigestAbout",
    make: (t, made) => {
      const digest: Step = { id: newID("s"), type: "list_due_digest", inputs: { list: made.list, days: "7" } };
      return { trigger: daily(), steps: [digest, { id: newID("s"), type: "send_channel", inputs: { channel: "", message: line(value(`${digest.id}.digest`, t("wfDigest"))) } }] };
    },
  },
  {
    key: "channel", title: "listWfChannel", about: "listWfChannelAbout",
    make: (t, made) => ({
      trigger: changed(made),
      steps: [{ id: newID("s"), type: "send_channel", inputs: { channel: "", message: line(value("trigger.user", t("wfWhoChanged")), words(` ${t("listWfChanged")} `), value("trigger.item", t("wfItem"))) } }],
    }),
  },
  {
    key: "notify", title: "listWfNotify", about: "listWfNotifyAbout",
    make: (_, made) => ({ trigger: changed(made), steps: [{ id: newID("s"), type: "list_notify", inputs: { list: made.list, item: "{{trigger.item}}", users: [made.me], message: "" } }] }),
  },
  { key: "form", title: "listWfForm", about: "listWfFormAbout", make: (_, made) => ({ trigger: { type: "link" }, steps: form(made) }) },
  {
    key: "formTold", title: "listWfFormTold", about: "listWfFormToldAbout",
    make: (t, made) => {
      const steps = form(made);
      const said = line(value(`${steps[0]!.id}.user`, t("wfWhoAnswered")), words(` ${t("listWfAdded")} `), value(`${steps[1]!.id}.item`, t("wfItem")));
      return { trigger: { type: "link" }, steps: [...steps, { id: newID("s"), type: "send_channel", inputs: { channel: "", message: said } }] };
    },
  },
];

/** A list's workflow made from one of its starters ("channel": a channel told
 * of changed items, "notify": the reader told in their activity), as a
 * field's "필드가 변경되면 알림" asks for that field: its ID, or "". */
export async function startListWorkflow(t: Words, key: "channel" | "notify", made: Made): Promise<string> {
  const one = STARTERS.find((starter) => starter.key === key)!;
  const { makeWorkflow } = await import("../workflow/Builder");
  return makeWorkflow(t(one.title), one.make(t, made), t(one.about));
}

export function ListWorkflows(props: { id: string; title: string; columns: Column[]; onBuild: (workflow: string) => void; onClose: () => void }) {
  const list = useList();
  const { t } = list;
  const [going, setGoing] = useState("");
  const setUp = async (one: Starter) => {
    setGoing(one.key);
    const { makeWorkflow } = await import("../workflow/Builder");
    const made: Made = { list: props.id, title: props.title || t("untitledList"), name: primaryOf(props.columns), me: list.me };
    const id = await makeWorkflow(t(one.title), one.make(t, made), t(one.about));
    setGoing("");
    if (id) (props.onClose(), props.onBuild(id));
  };
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-list-workflows" role="dialog" aria-label={t("workflowWord")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("workflowWord")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-list-wf-card m-list-wf-lead">
          <strong>{t("listWfLead")}</strong>
          <p>{t("listWfLeadAbout")}</p>
        </div>
        <div className="m-list-wf-card">
          <strong>{t("listWfAvailable")}</strong>
          <small>{t("listWfAvailableAbout")}</small>
          {STARTERS.map((one) => (
            <div key={one.key} className="m-list-wf-line">
              <span className="m-list-wf-mark"><I.Workflow size={20} /></span>
              <span className="m-list-wf-words">
                <strong>{t(one.title)}</strong>
                <small>{t(one.about)}</small>
              </span>
              <button type="button" className="m-outline m-small" disabled={going !== ""} onClick={() => void setUp(one)}>{t("listWfSetUp")}</button>
            </div>
          ))}
        </div>
        <button type="button" className="m-plain m-list-wf-own" disabled={going !== ""} onClick={() => void import("../workflow/Builder").then(({ makeWorkflow }) => makeWorkflow(t("wfUntitled"))).then((id) => id && (props.onClose(), props.onBuild(id)))}>
          {t("listWfOwn")}
        </button>
        <GuideLink to="workflows" marked>{t("learnMore")}</GuideLink>
      </div>
    </Over>
  );
}
