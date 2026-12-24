// Bringing a workspace over from Slack: the
// export given, what is in it looked over — who is who here, which channels
// come and where to —, then brought in while everyone goes on working.
import { useEffect, useRef, useState } from "react";

import { sayWhy } from "./adminCalls";
import { callMethod, list } from "./adminCalls";
import { AT, channelText } from "../channelMark";
import { Confirm } from "../Confirm";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { useLive } from "../liveBus";
import { listed } from "../namesSaid";
import { PeoplePicker } from "../PeoplePicker";
import { unheard } from "../unheard";
import { upload } from "../useAttachments";
import { sentences, type Word } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";
import { DataTabs } from "./DataTabs";
import { ImportLines } from "./ImportLines";

// either: those here they may be, where it isn't sure which.
type Person = { id: string; name: string; email?: string; bot?: boolean; gone?: boolean; as?: string; either?: string[] };
type Channel = { id: string; name: string; kind: "public" | "private" | "im" | "mpim"; archived?: boolean; members: number; days: number; into: string; done?: boolean; messages: number };
// traced: what it brings can be taken back (Reverse Import); removing: it
// is being; removed: when it was.
type Plan = {
  people?: Person[]; channels?: Channel[]; files: boolean; messages: number; files_brought: number; files_left: number; error?: string;
  traced?: boolean; removing?: number; removed?: number;
};
// resumable: its export is still kept, to start or go on with; one refused,
// or thrown away, stays among them canceled, with none.
type Import = { id: string; status: "queued" | "running" | "completed" | "failed" | "canceled"; date_created: number; date_finished?: number; plan: Plan; resumable?: boolean };
// A channel of this workspace a conversation may go into, as the server
// chose among them in looking the export over.
type Target = { id: string; name: string; is_private?: boolean; is_archived?: boolean };

const STATES: Record<Import["status"], Word> = { queued: "importReady", running: "importRunning", completed: "importDone", failed: "importFailed", canceled: "importStopped" };
// One stopped before its end is there to go on with; one thrown away isn't.
const stateOf = (one: Import): Word => (one.status === "canceled" && one.resumable && !one.plan.removed ? "importPaused" : STATES[one.status]);

export default function ImportPage(props: AdminShared) {
  const { t } = props;
  const [imports, setImports] = useState<Import[] | null>(null);
  const [targets, setTargets] = useState<Target[]>([]);
  const [open, setOpen] = useState("");
  const [why, setWhy] = useState("");
  const [going, setGoing] = useState(false);
  const [lines, setLines] = useState(false);
  const file = useRef<HTMLInputElement>(null);
  const load = async () => {
    const answer = await callMethod("imports.list");
    if (answer.ok) (setImports(list<Import>(answer, "imports") ?? []), setTargets(list<Target>(answer, "targets") ?? []));
    else setWhy(whyWords(t, answer.error));
  };
  useEffect(() => void load(), []);
  useLive((event) => {
    if (event.type === "import_changed" || unheard(event, /^import_changed$/)) void load();
  });
  // Gives a file to be looked over; what was wrong with it is said here, or
  // where it was given (csv).
  const give = async (given?: File, args: Record<string, string> = {}): Promise<string> => {
    if (!given) return "";
    setGoing(true);
    setWhy("");
    const went = await upload(given, given.name);
    const answer = "why" in went ? { ok: false as const, error: went.why } : await callMethod("imports.open", { upload_id: went.id, ...args });
    setGoing(false);
    // One refused stays among the imports, canceled with its problem.
    if (!answer.ok) {
      const said = answer.error === "not_a_message_line" ? t("importCsvLine", { line: String((answer as { detail?: string }).detail) }) : whyWords(t, answer.error);
      await load();
      if (!args.kind) setWhy(said);
      return said;
    }
    const made = (answer as Record<string, unknown>).import as Import;
    await load();
    (setLines(false), setOpen(made.id));
    return "";
  };
  const one = imports?.find((each) => each.id === open);
  if (one) return <OneImport key={one.id} {...props} one={one} targets={targets} onBack={() => setOpen("")} onChanged={load} />;
  if (lines) return <ImportLines {...props} going={going} give={give} onBack={() => setLines(false)} />;
  return (
    <>
      <AdminHead title={t("adminImport")} help={t("importHelp")} />
      <DataTabs {...props} at="import" />
      <input ref={file} type="file" accept=".zip,application/zip" hidden aria-label={t("importGive")} onChange={(event) => (void give(event.target.files?.[0]), (event.target.value = ""))} />
      <div className="m-import-ways">
        <div>
          <span><strong>{t("importFromSlack")}</strong><small className="m-dim">{t("importFromSlackHelp")}</small></span>
          <button type="button" className="m-green" disabled={going} aria-busy={going || undefined} onClick={() => file.current?.click()}><I.Upload size={16} /> {t(going ? "importLooking" : "importGive")}</button>
        </div>
        <div>
          <span><strong>{t("importFromLines")}</strong><small className="m-dim">{t("importFromLinesHelp")}</small></span>
          <button type="button" className="m-green" disabled={going} onClick={() => setLines(true)}><I.Upload size={16} /> {t("importLines")}</button>
        </div>
      </div>
      <ol className="m-admin-steps"><li>{t("importStepExport")}</li><li>{t("importStepGive")}</li><li>{t("importStepStart")}</li></ol>
      {why && <p className="m-kit-wrong" role="alert">{why}</p>}
      {imports?.map((each) => (
        <button key={each.id} type="button" className="m-admin-line" onClick={() => setOpen(each.id)}>
          <strong>{new Intl.DateTimeFormat(props.language, { dateStyle: "medium", timeStyle: "short" }).format(new Date(each.date_created * 1000))}</strong>
          <span>{t(stateOf(each))}</span>
          <span className="m-dim">{each.plan.error ? whyWords(t, each.plan.error) : each.plan.messages > 0 || each.status !== "queued" ? t("importMessages", { count: each.plan.messages }) : ""}</span>
          <I.CaretRight size={14} />
        </button>
      ))}
      <Unclaimed {...props} />
    </>
  );
}

function OneImport(props: AdminShared & { one: Import; targets: Target[]; onBack: () => void; onChanged: () => Promise<void> }) {
  const { t, one } = props;
  const { plan } = one;
  const [people, setPeople] = useState<Record<string, string>>({});
  const [into, setInto] = useState<Record<string, string>>({});
  const [files, setFiles] = useState(plan.files);
  const [why, setWhy] = useState("");
  const [dropping, setDropping] = useState(false);
  const [removing, setRemoving] = useState(false);
  const choosing = (one.status === "queued" || one.status === "failed" || one.status === "canceled") && one.resumable !== false;
  const call = async (method: string, args: Record<string, string> = {}) => {
    setWhy("");
    const answer = await callMethod(method, { import_id: one.id, ...args });
    if (!answer.ok) setWhy(answer.error);
    await props.onChanged();
    return answer.ok;
  };
  const start = () => call("imports.start", { people: JSON.stringify(people), channels: JSON.stringify(into), files: String(files) });
  const persons = (plan.people ?? []).filter((person) => !person.bot);
  const asOf = (person: Person) => people[person.id] ?? person.as ?? "";
  const intoOf = (channel: Channel) => into[channel.id] ?? channel.into;
  const channels = (plan.channels ?? []).filter((channel) => channel.kind === "public" || channel.kind === "private");
  const direct = (plan.channels ?? []).length - channels.length;
  const coming = channels.filter((channel) => intoOf(channel) !== "skip");
  const done = (plan.channels ?? []).filter((channel) => channel.done).length;
  return (
    <>
      <AdminHead title={t(stateOf(one))} help={plan.messages > 0 ? t("importMessages", { count: plan.messages }) : choosing ? t("importLookOver") : undefined}>
        <span className="m-app-buttons">
          <button type="button" className="m-plain" onClick={props.onBack}>{t("kitBack")}</button>
          {one.status === "queued" && <button type="button" className="m-plain" onClick={() => setDropping(true)}>{t("importDrop")}</button>}
          {one.status === "running" && <button type="button" className="m-plain" onClick={() => void call("imports.cancel")}>{t("importStop")}</button>}
          {plan.traced && one.status !== "running" && one.status !== "queued" && !plan.removed && (
            <button type="button" className="m-plain" disabled={!!plan.removing} aria-busy={!!plan.removing || undefined} onClick={() => setRemoving(true)}>{t("importRemove")}</button>
          )}
          {choosing && <button type="button" className="m-green" onClick={() => void start()}>{t(one.status === "queued" ? "importStart" : "importGoOn")}</button>}
        </span>
      </AdminHead>
      {(why || plan.error) && <p className="m-kit-wrong" role="alert">{whyWords(t, why || plan.error || "")}</p>}
      {one.status === "running" && (
        <div role="status">
          <progress max={(plan.channels ?? []).length || 1} value={done} />
          <p className="m-dim">
            {t("importProgress", { done, all: (plan.channels ?? []).length, count: (plan.channels ?? []).length })}
            {plan.files_brought + plan.files_left > 0 && ` · ${t("importFiles", { count: plan.files_brought })}`}
          </p>
        </div>
      )}
      {one.status === "completed" && (plan.files_brought > 0 || plan.files_left > 0) && <p>{sentences(t, [t("importFiles", { count: plan.files_brought }), plan.files_left > 0 && t("importFilesLeft", { count: plan.files_left })])}</p>}
      {one.status === "completed" && !plan.removed && (
        <section className="m-admin-chosen">
          <h2>{t("importChannels", { count: coming.length })}</h2>
          {coming.map((channel) => (
            <button key={channel.id} type="button" className="m-admin-line" onClick={() => props.onChannel(intoOf(channel))}>
              <strong>{channel.kind === "private" ? <I.Lock size={14} /> : <I.Hash size={14} />} {props.targets.find((here) => here.id === channel.into)?.name ?? channel.name}</strong>
              <span className="m-dim">{channel.archived && t("importArchived")}</span>
              <span className="m-dim">{t("importMessages", { count: channel.messages })}</span>
              <I.CaretRight size={14} />
            </button>
          ))}
        </section>
      )}
      {choosing && (
        <>
          <section className="m-admin-chosen">
            <h2>{t("importPeople", { count: persons.length })}</h2>
            <p className="m-dim">{t("importPeopleHelp")}</p>
            {persons.map((person) => (
              <div key={person.id} className="m-admin-pair">
                <span><strong>{person.name}</strong>{person.gone && <small className="m-dim"> {t("adminGone")}</small>}<br /><small className="m-dim">{person.email}</small>
                  {person.either && !(person.id in people) && <><br /><small role="note">{t("importEither", { names: listed(person.either.map((id) => props.names[id] ?? id)) })}</small></>}</span>
                <I.ArrowRight size={16} />
                <PeoplePicker t={t} label={person.name} placeholder={t("importNameOnly")} choices={props.people} picked={asOf(person) ? [asOf(person)] : []}
                  onPick={(ids) => setPeople({ ...people, [person.id]: ids.at(-1) ?? "" })} />
              </div>
            ))}
          </section>
          <section className="m-admin-chosen">
            <h2>{t("importChannels", { count: coming.length })}</h2>
            {direct > 0 && <p className="m-dim">{t("importDirect", { count: direct })}</p>}
            {channels.map((channel) => (
              <div key={channel.id} className="m-admin-pair">
                <span>
                  {channel.kind === "private" ? <I.Lock size={14} /> : <I.Hash size={14} />} <strong>{channel.name}</strong>{channel.archived && <small className="m-dim"> {t("importArchived")}</small>}
                  <br />
                  <small className="m-dim">{t("memberCount", { count: channel.members })} · {t("importDays", { count: channel.days })}</small>
                </span>
                <I.ArrowRight size={16} />
                <select aria-label={channel.name} value={intoOf(channel)} onChange={(event) => setInto({ ...into, [channel.id]: event.target.value })}>
                  <option value="new">{t("importNew")}</option>
                  <option value="skip">{t("importSkip")}</option>
                  <optgroup label={t("importInto")}>
                    {props.targets.filter((here) => !here.is_private === (channel.kind === "public")).map((here) => <option key={here.id} value={here.id}>{channelText(`#${AT}`, here.name, here.is_private)}</option>)}
                  </optgroup>
                </select>
              </div>
            ))}
          </section>
          <label className="m-admin-check"><input type="checkbox" checked={files} onChange={(event) => setFiles(event.target.checked)} /> <span>{t("importBringFiles")}<br /><small className="m-dim">{t("importBringFilesHelp")}</small></span></label>
        </>
      )}
      {dropping && <Confirm t={t} danger title={t("importDropTitle")} help={t("importDropHelp")} yes={t("importDropTitle")} no={t("importDropNo")} onClose={() => setDropping(false)}
        onYes={() => (setDropping(false), void call("imports.cancel").then((went) => went && props.onBack()))} />}
      {removing && (
        <Confirm t={t} danger title={t("importRemoveAsk")} yes={t("importRemove")} onClose={() => setRemoving(false)} onYes={() => (setRemoving(false), void call("imports.remove"))}
          help={t("importRemoveHelp", { date: new Intl.DateTimeFormat(props.language, { dateStyle: "long", timeStyle: "short" }).format(new Date((one.date_finished || one.date_created) * 1000)) })} />
      )}
    </>
  );
}

type Left = { id: string; name: string; email?: string; messages: number };

/** Those brought over with no account here: what they wrote given to who
 * they are, once they have come. */
function Unclaimed(props: AdminShared) {
  const { t, say } = props;
  const [left, setLeft] = useState<Left[]>([]);
  const [asking, setAsking] = useState<{ from: Left; to: string } | null>(null);
  const load = async () => {
    const answer = await callMethod("imports.people.list");
    if (answer.ok) setLeft(list<Left>(answer, "people") ?? []);
    else sayWhy(answer.error);
  };
  useEffect(() => void load(), []);
  useLive((event) => {
    if (event.type === "import_changed" && event.status === "completed") void load();
  });
  if (left.length === 0) return null;
  const claim = async (from: Left, to: string) => {
    const answer = await callMethod("imports.people.claim", { imported: from.id, user: to });
    if (answer.ok) say(t("importClaimed", { name: from.name }));
    else sayWhy(answer.error);
    void load();
  };
  return (
    <section className="m-admin-chosen">
      <h2>{t("importUnclaimed", { count: left.length })}</h2>
      <p className="m-dim">{t("importUnclaimedHelp")}</p>
      {left.map((one) => (
        <div key={one.id} className="m-admin-pair">
          <span><strong>{one.name}</strong><br /><small className="m-dim">{[one.email, t("importMessages", { count: one.messages })].filter(Boolean).join(" · ")}</small></span>
          <I.ArrowRight size={16} />
          <PeoplePicker t={t} label={one.name} placeholder={t("wfPickPeople")} choices={props.people} picked={[]} onPick={([to]) => to && setAsking({ from: one, to })} />
        </div>
      ))}
      {asking && (
        <Confirm
          t={t}
          title={t("importClaimAsk", { from: asking.from.name, to: props.names[asking.to] ?? "" })}
          help={t("importClaimHelp", { from: asking.from.name })}
          yes={t("importClaimYes")}
          onClose={() => setAsking(null)}
          onYes={() => (void claim(asking.from, asking.to), setAsking(null))}
        />
      )}
    </section>
  );
}
