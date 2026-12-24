// The windows of a channel's ⋯ on the admin pages' channel list: its members
// added, its channel managers changed, its members taken out, who may post, its
// name changed. Each changes nothing until its own button, and says there why
// the server refused.
import { useEffect, useState, type ReactNode } from "react";

import { callMethod, list } from "./adminCalls";
import { AT, channelText, ChannelWordsOf } from "../channelMark";
import { PostingWindow } from "../ChannelPermissions";
import type { ChannelRules } from "../channelRules";
import { Over } from "../Confirm";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { PeoplePicker, type Choice } from "../PeoplePicker";
import type { Words } from "../words";
import "./channelWindows.css";

export type ChannelOf = { id: string; name: string; is_private?: boolean };
type Person = { id: string; name: string; email: string };
type Account = { id: string; full_name?: string; username?: string; email?: string };

/** A window over the admin page: its title (and what it is of), what it holds, Cancel and its own button;
 * ✕ beside its title but where it has none (bare). */
type WindowProps = { t: Words; title: string; of?: ReactNode; why: string; wide?: boolean; bare?: boolean; yes: string; ready: boolean; going: boolean; onClose: () => void; onYes: () => void };

/** The channel a window is of, a private one with its lock. */
const Named = ({ channel }: { channel: ChannelOf }) => <ChannelWordsOf id={channel.id} known={channel.is_private} said={`# ${AT}`} name={channel.name} />;

function Window(props: WindowProps & { children: ReactNode }) {
  const { t } = props;
  return (
    <Over onClose={props.onClose}>
      <form className={`m-modal m-channel-rules${props.wide ? " m-admin-people-window" : ""}`} role="dialog" aria-label={props.title} onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => (event.preventDefault(), props.onYes())}>
        <div className="m-dialog-head">
          <div>
            <h2>{props.title}</h2>
            {props.of && <p className="m-dim">{props.of}</p>}
          </div>
          {!props.bare && <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>}
        </div>
        {props.children}
        {props.why && <p className="m-start-error" role="alert">{props.why}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={props.going || !props.ready}>{props.yes}</button>
        </div>
      </form>
    </Over>
  );
}

/** Runs one change, saying why it was refused; true once done. */
function useChange(t: Words) {
  const [going, setGoing] = useState(false);
  const [why, setWhy] = useState("");
  const run = async (calls: [string, Record<string, string>][]) => {
    setGoing(true);
    setWhy("");
    for (const [method, args] of calls) {
      const answer = await callMethod(method, args);
      if (!answer.ok) return setGoing(false), setWhy(whyWords(t, answer.error)), false;
    }
    setGoing(false);
    return true;
  };
  return { going, why, run };
}

export function AddMembers(props: { t: Words; channel: ChannelOf; people: Choice[]; onClose: () => void; onDone: () => void }) {
  const { t, channel } = props;
  const [picked, setPicked] = useState<string[]>([]);
  const change = useChange(t);
  const add = async () => (await change.run([["admin.conversations.invite", { channel_id: channel.id, user_ids: picked.join(",") }]])) && props.onDone();
  const said = (word: "adminChAddTitle" | "adminChAddHelp") => channelText(t(word, { channel: `#${AT}` }), channel.name, channel.is_private);
  return (
    <Window t={t} title={said("adminChAddTitle")} why={change.why} yes={t("add")} ready={picked.length > 0} going={change.going} onClose={props.onClose} onYes={() => void add()}>
      <PeoplePicker t={t} label={t("adminChAddFind")} placeholder={t("adminChAddFind")} autoFocus choices={props.people} picked={picked} onPick={setPicked} />
      <p className="m-dim m-admin-window-help">{said("adminChAddHelp")}</p>
    </Window>
  );
}

/** The channel's members, with their names and addresses, as the workspace's accounts say them. */
function useMembers(t: Words, channel: string, managers: boolean) {
  const [people, setPeople] = useState<Person[] | null>(null);
  const [chosen, setChosen] = useState<string[]>([]);
  const [why, setWhy] = useState("");
  useEffect(() => {
    void (async () => {
      const [members, accounts, roles] = await Promise.all([
        callMethod("conversations.members", { channel, limit: "1000" }),
        callMethod("admin.users.list"),
        managers ? callMethod("admin.roles.listAssignments", { role_ids: "Rl0A", entity_ids: channel }) : Promise.resolve(null),
      ]);
      const refused = [members, accounts, roles].find((answer) => answer && !answer.ok);
      if (refused && !refused.ok) return setWhy(whyWords(t, refused.error));
      if (!members.ok || !accounts.ok) return;
      const known = new Map((list<Account>(accounts, "users") ?? []).map((one) => [one.id, one]));
      const ids = list<string>(members, "members") ?? [];
      setPeople(ids.map((id) => ({ id, name: known.get(id)?.full_name || known.get(id)?.username || id, email: known.get(id)?.email ?? "" })));
      if (roles) setChosen((list<{ user_id: string }>(roles, "role_assignments") ?? []).map((one) => one.user_id));
    })();
  }, [channel]);
  return { people, chosen, why };
}

/** People in a table to tick: a band over it (how many, or what is ticked), a filter by name or address. */
function PeopleTable(props: { t: Words; people: Person[]; band: ReactNode; filter: string; ticked: Set<string>; onTick: (ticked: Set<string>) => void; dim?: (one: Person) => boolean }) {
  const { t, ticked } = props;
  const [find, setFind] = useState("");
  const [onlyTicked, setOnlyTicked] = useState(false);
  const wanted = find.trim().toLowerCase();
  const shown = props.people.filter((one) => (!onlyTicked || ticked.has(one.id)) && [one.name, one.email].some((word) => word.toLowerCase().includes(wanted)));
  const tick = (id: string, on: boolean) => {
    const next = new Set(ticked);
    if (on) next.add(id);
    else next.delete(id);
    props.onTick(next);
  };
  const all = shown.length > 0 && shown.every((one) => ticked.has(one.id));
  const tickShown = (on: boolean) => props.onTick(new Set(on ? [...ticked, ...shown.map((one) => one.id)] : [...ticked].filter((id) => !shown.some((one) => one.id === id))));
  return (
    <div className="m-admin-people">
      <div className="m-admin-people-band">
        {ticked.size > 0 ? (
          <span className="m-admin-people-ticked">
            <button type="button" className="m-icon-button" aria-label={t("clearPicked")} onClick={() => (props.onTick(new Set()), setOnlyTicked(false))}><I.Close size={14} /></button>
            <strong>{t("adminChTicked", { count: ticked.size })}</strong>
            <button type="button" className="m-link-button" aria-pressed={onlyTicked} onClick={() => setOnlyTicked(!onlyTicked)}>{t("adminChTickedOnly")}</button>
          </span>
        ) : null}
        {props.band}
        <input type="search" value={find} placeholder={props.filter} aria-label={props.filter} onChange={(event) => setFind(event.target.value)} />
      </div>
      <table>
        <thead>
          <tr>
            <th><input type="checkbox" aria-label={t("selectAll")} checked={all} onChange={(event) => tickShown(event.target.checked)} /></th>
            <th>{t("holdName")}</th>
            <th>{t("emailAddress")}</th>
          </tr>
        </thead>
        <tbody>
          {shown.map((one) => (
            <tr key={one.id} className={props.dim?.(one) ? "m-admin-gone" : undefined}>
              <td><input type="checkbox" aria-label={one.name} checked={ticked.has(one.id)} onChange={(event) => tick(one.id, event.target.checked)} /></td>
              <td>{one.name}</td>
              <td>{one.email}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** The channel's managers: those ticked are taken off on Remove, those added made managers — all on Save. */
export function EditManagers(props: { t: Words; channel: ChannelOf; onClose: () => void; onDone: () => void }) {
  const { t, channel } = props;
  const members = useMembers(t, channel.id, true);
  const [managers, setManagers] = useState<string[] | null>(null);
  const [ticked, setTicked] = useState(new Set<string>());
  const [adding, setAdding] = useState(false);
  const change = useChange(t);
  const now = managers ?? members.chosen;
  const before = new Set(members.chosen);
  const added = now.filter((id) => !before.has(id));
  const gone = members.chosen.filter((id) => !now.includes(id));
  const save = async () => {
    const calls: [string, Record<string, string>][] = [];
    if (added.length) calls.push(["admin.roles.addAssignments", { role_id: "Rl0A", entity_ids: channel.id, user_ids: added.join(",") }]);
    if (gone.length) calls.push(["admin.roles.removeAssignments", { role_id: "Rl0A", entity_ids: channel.id, user_ids: gone.join(",") }]);
    if (await change.run(calls)) props.onDone();
  };
  const people = members.people ?? [];
  const band = ticked.size > 0
    ? <button type="button" className="m-link-button" onClick={() => (setManagers(now.filter((id) => !ticked.has(id))), setTicked(new Set()))}>{t("remove")}</button>
    : (
      <span>
        {t("adminChManagersCount", { count: now.length })}
        <button type="button" className="m-link-button" onClick={() => setAdding(!adding)}>{t("add")}</button>
      </span>
    );
  return (
    <Window t={t} wide bare title={channelText(t("adminChManagersTitle", { channel: `#${AT}` }), channel.name, channel.is_private)} why={members.why || change.why} yes={t("save")} ready={added.length + gone.length > 0}
      going={change.going} onClose={props.onClose} onYes={() => void save()}>
      {adding && (
        <PeoplePicker t={t} label={t("managersPick")} placeholder={t("managersPick")} autoFocus choices={people.filter((one) => !now.includes(one.id))} picked={[]}
          onPick={(picked) => (setManagers([...now, ...picked]), setAdding(false))} />
      )}
      <PeopleTable t={t} people={people.filter((one) => now.includes(one.id))} band={band} filter={t("adminChFilterNameEmail")} ticked={ticked} onTick={setTicked} />
    </Window>
  );
}

/** Takes the ticked members out of the channel. */
export function RemoveMembers(props: { t: Words; channel: ChannelOf; me: string; onClose: () => void; onDone: () => void }) {
  const { t, channel } = props;
  const members = useMembers(t, channel.id, false);
  const [ticked, setTicked] = useState(new Set<string>());
  const change = useChange(t);
  const remove = async () => (await change.run([...ticked].map((user): [string, Record<string, string>] => ["admin.conversations.kick", { channel_id: channel.id, user_id: user }]))) && props.onDone();
  const people = members.people ?? [];
  return (
    <Window t={t} wide title={t("adminChRemoveTitle")} why={members.why || change.why} yes={t("remove")} ready={ticked.size > 0} going={change.going} onClose={props.onClose} onYes={() => void remove()}>
      <PeopleTable t={t} people={people} band={ticked.size > 0 ? null : <span>{t("adminChMembersCount", { count: people.length })}</span>} filter={t("filterByName")}
        ticked={ticked} onTick={setTicked} dim={(one) => one.id === props.me} />
    </Window>
  );
}

/** The channel's name, by the rules for one: what is left of 80 said beside it. */
export function RenameChannel(props: { t: Words; channel: ChannelOf; onClose: () => void; onDone: () => void }) {
  const { t, channel } = props;
  const [name, setName] = useState(channel.name);
  const change = useChange(t);
  const rename = async () => (await change.run([["admin.conversations.rename", { channel_id: channel.id, name: name.trim() }]])) && props.onDone();
  return (
    <Window t={t} title={t("adminChRename")} of={<Named channel={channel} />} why={change.why} yes={t("adminChRename")} ready={Boolean(name.trim()) && name.trim() !== channel.name} going={change.going}
      onClose={props.onClose} onYes={() => void rename()}>
      <label className="m-field-label" htmlFor="m-admin-rename">{t("holdName")}</label>
      <div className="m-admin-rename">
        <span aria-hidden="true">{channel.is_private ? <I.Lock size={14} /> : "#"}</span>
        <input id="m-admin-rename" autoFocus value={name} maxLength={80} onChange={(event) => setName(event.target.value.toLowerCase().replace(/[\s.]/g, "-"))} />
        <small className="m-dim">{80 - name.length}</small>
      </div>
      <p className="m-dim m-admin-window-help">{t("adminChRenameHelp")}</p>
    </Window>
  );
}

/** Who may post in the channel: what it says now read first, then the channel's own window for it. */
export function EditPosting(props: { t: Words; channel: ChannelOf; people: Choice[]; onClose: () => void }) {
  const { t, channel } = props;
  const [rules, setRules] = useState<ChannelRules | null>(null);
  const [why, setWhy] = useState("");
  useEffect(() => {
    void callMethod("conversations.rules", { channel: channel.id }).then((answer) =>
      answer.ok ? setRules({ prefs: answer.prefs, mayPost: true, mayThread: true, mayTab: true, mayCall: {}, mayAct: {} }) : setWhy(whyWords(t, answer.error)),
    );
  }, [channel.id]);
  if (rules) return <PostingWindow t={t} channel={channel.id} rules={rules} people={props.people} onClose={props.onClose} />;
  return why ? <Window t={t} title={t("adminChPosting")} of={<Named channel={channel} />} why={why} yes={t("save")} ready={false} going={false} onClose={props.onClose} onYes={() => undefined}>{null}</Window> : null;
}
