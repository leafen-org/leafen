// Information barriers: groups whose people don't speak between themselves.
import { useState } from "react";

import { sayCant, sayWhy } from "./adminCalls";
import { callMethod, list } from "./adminCalls";
import { Confirm } from "../Confirm";
import * as I from "../icons";
import { PeoplePicker } from "../PeoplePicker";
import { ReadEnd } from "../ReadEnd";
import { useRead } from "../useRead";
import { enabledGroups } from "../usergroups";
import { AdminHead, type AdminShared } from "./AdminPage";
import { listed } from "../namesSaid";
import "./bridges.css";

type Group = { id: string; name?: string; handle?: string };
type Barrier = { id: string; primary_usergroup: Group; barriered_from_usergroups: Group[] };
const nameOf = (group: Group) => (group.handle ? `@${group.handle}` : group.id);

export default function Barriers({ t }: AdminShared) {
  const [primary, setPrimary] = useState("");
  const [others, setOthers] = useState<string[]>([]);
  const [dropping, setDropping] = useState<Barrier | null>(null);
  const groups = enabledGroups().map((one) => ({ id: one.id, name: `@${one.handle}` }));
  const read = useRead<Barrier>("barriers", async () => {
    const answer = await callMethod("admin.barriers.list");
    return answer.ok ? { items: list<Barrier>(answer, "barriers") ?? [], next: "" } : { why: answer.error };
  });
  const run = async (method: string, args: Record<string, string>) => {
    const answer = await callMethod(method, args);
    if (answer.ok) read.reload();
    else if (answer.error === "primary_usergroup_already_in_use") sayCant(t("barrierTaken"));
    else sayWhy(answer.error);
    return answer.ok;
  };
  const add = async () => {
    if (await run("admin.barriers.create", { primary_usergroup_id: primary, barriered_from_usergroup_ids: others.join(","), restricted_subjects: "im,mpim,call" })) (setPrimary(""), setOthers([]));
  };
  return (
    <>
      <AdminHead title={t("adminBarriers")} help={t("adminBarriersHelp")} />
      {read.items.map((one) => (
        <div key={one.id} className="m-admin-bridge">
          <span>{nameOf(one.primary_usergroup)}</span>
          <I.Lock size={14} />
          <span>{listed(one.barriered_from_usergroups.map(nameOf))}</span>
          <button type="button" className="m-icon-button" aria-label={t("delete")} title={t("delete")} onClick={() => setDropping(one)}><I.Trash size={16} /></button>
        </div>
      ))}
      <ReadEnd t={t} read={read} words={t("barriersFailed")} />
      {groups.length < 2 ? <p className="m-dim">{t("barrierNeedsGroups")}</p> : (
        <div className="m-admin-form m-admin-chosen">
          <div className="m-wf-field">
            <span>{t("barrierGroup")}</span>
            <PeoplePicker t={t} label={t("barrierGroup")} placeholder={t("wfPickGroup")} choices={groups.filter((one) => !others.includes(one.id))}
              picked={primary ? [primary] : []} onPick={(ids) => setPrimary(ids.at(-1) ?? "")} />
          </div>
          <div className="m-wf-field"><span>{t("barrierFrom")}</span><PeoplePicker t={t} label={t("barrierFrom")} placeholder={t("wfPickGroup")} choices={groups.filter((one) => one.id !== primary)} picked={others} onPick={setOthers} /></div>
          <button type="button" className="m-green" disabled={!primary || others.length === 0} onClick={() => void add()}>{t("barrierAdd")}</button>
        </div>
      )}
      {dropping && <Confirm t={t} danger title={t("barrierDropAsk")} help={t("barrierDropHelp")} yes={t("delete")} onClose={() => setDropping(null)} onYes={() => (setDropping(null), void run("admin.barriers.delete", { barrier_id: dropping.id }))} />}
    </>
  );
}
