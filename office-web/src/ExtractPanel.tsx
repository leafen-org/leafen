// Data › Data extraction, as the original's side sheet: with people or file
// chips picked, which of their facts to draw out and where to, and Extract;
// with none, how chips come to be there; with chips of both kinds, each
// kind's facts, each fact in a column of its own. A sheet's chip is a link
// (menus/smartChips.ts), so its facts are the drive's: a person's name and
// address, a file's name, owner, times and type. They go in as values, as an
// Excel file keeps them.
import { useCallback, useEffect, useRef, useState } from "react";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { CloseIcon } from "@leafen/shared-web/icons";
import { t, type MessageKey } from "./i18n";
import { drawn } from "./engineCalls";
import { eachOnce, linksPicked } from "./menus/chipCells";
import { fileIdOf, personOf } from "./menus/chipSources";
import { writeAreas, type Area } from "./menus/sheetCells";
import { officeJson } from "./shownNames";
import { letters, place } from "./menus/smartChips";

type Engine = (command: string, params?: object) => Promise<unknown>;
type Kind = "person" | "file";
/** A chip found among the cells picked: where it is and what it links to. */
type Found = { cell: string; kind: Kind; target: string };
type Facts = Record<string, string>;

const fields: Record<Kind, [string, MessageKey][]> = {
  person: [["name", "extract.name"], ["email", "extract.email"]],
  file: [["name", "extract.fileName"], ["owner", "extract.owner"], ["createdTime", "extract.created"], ["modifiedTime", "extract.modified"],
    ["lastModifyingUser", "extract.modifiedBy"], ["mimeType", "extract.type"]],
};

/** A time as a sheet reads one, in the person's own clock. */
const when = (iso?: string) => {
  if (!iso) return "";
  const at = new Date(iso);
  const two = (n: number) => String(n).padStart(2, "0");
  return `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())} ${two(at.getHours())}:${two(at.getMinutes())}:${two(at.getSeconds())}`;
};

/** A chip's facts, as the drive tells them; null where it wouldn't. */
async function factsOf(kind: Kind, target: string): Promise<Facts | null> {
  if (kind === "person") {
    const email = decodeURIComponent(target.replace(/^mailto:/iu, ""));
    const person = await personOf(email);
    return { name: person?.name ?? "", email };
  }
  const answer = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileIdOf(target) ?? "")}?fields=name,mimeType,createdTime,modifiedTime,owners(displayName),lastModifyingUser(displayName)`).catch(() => null);
  type File = { name?: string; mimeType?: string; createdTime?: string; modifiedTime?: string; owners?: { displayName?: string }[];
    lastModifyingUser?: { displayName?: string } };
  if (!answer?.ok) return null;
  const file = await officeJson<File>(answer);
  return { name: file.name ?? "", owner: file.owners?.[0]?.displayName ?? "", createdTime: when(file.createdTime), modifiedTime: when(file.modifiedTime),
    lastModifyingUser: file.lastModifyingUser?.displayName ?? "", mimeType: file.mimeType ?? "" };
}

/** Words a cell takes as they are, not as a formula. */
const asText = (value: string) => (/^[=+\-@]/u.test(value) ? `'${value}` : value);

export function ExtractPanel({ engine, seen, ran, onClose }: {
  engine: Engine;
  /** Changes as the person picks other cells: the chips are read again. */
  seen: unknown;
  ran: () => void;
  onClose: () => void;
}) {
  const [found, setFound] = useState<Found[] | null>(null);
  /** The sheet the chips found are in, where their facts go whatever sheet is shown by the time the drive has told them. */
  const [sheet, setSheet] = useState("");
  const asked = useRef(0);
  const [chosen, setChosen] = useState<string[]>([]);
  const [to, setTo] = useState("");
  const [busy, setBusy] = useState(false);
  /** The top of the range picked, which the place the facts go to stands beside. */
  const top = useRef(1);
  /** The place last offered, by its sheet. */
  const offeredAt = useRef("");
  /** What the last extraction couldn't do, and whether the cells picked couldn't all be read. */
  const [said, setSaid] = useState("");
  const [unread, setUnread] = useState(false);
  const read = useCallback(async () => {
    const mine = (asked.current += 1);
    // Every cell of the range picked that the sheet holds anything in, read a block at a time till other cells are picked.
    // Cells the engine wouldn't tell, after it was asked again: said, not taken for cells without chips.
    const picked = await linksPicked(engine, { first: true, still: () => mine === asked.current }).catch(() => (mine === asked.current && setUnread(true), null));
    if (!picked || mine !== asked.current) return;
    const { sheet: shown, chosen: { from: [, r1], to: [c2] }, links } = picked;
    setSheet(shown);
    setFound(links.flatMap(({ cell, target }): Found[] => (/^mailto:/iu.test(target) ? [{ cell, kind: "person", target }] : fileIdOf(target) ? [{ cell, kind: "file", target }] : [])));
    // Beside the chips, in the first column past what is picked: offered again only as other cells are picked, what
    // the person typed there kept while the page reads the same ones again.
    const beside = `${letters(c2 + 1)}${r1}`;
    if (`${shown}!${beside}` !== offeredAt.current) {
      [offeredAt.current, top.current] = [`${shown}!${beside}`, r1];
      setTo(beside);
    }
    setUnread(false);
  }, [engine]);
  useEffect(() => void read(), [read, seen]);

  // The kinds of chips picked, in the order the original lists them, and each one's facts by "kind.field".
  const kinds = (["person", "file"] as Kind[]).filter((one) => found?.some((chip) => chip.kind === one));
  const kind: Kind | null = kinds[0] ?? null;
  const offered = kinds.flatMap((one) => fields[one].map(([field, label]): [string, MessageKey, Kind] => [`${one}.${field}`, label, one]));
  const extract = async () => {
    if (!found?.length || !kind || !chosen.length) return;
    setBusy(true);
    setSaid("");
    const [column, row] = place(to);
    const columns = offered.filter(([key]) => chosen.includes(key));
    // Each chip's facts asked of the drive once, a few at a time, however many cells it is in.
    const facts = await eachOnce(found.map((chip) => `${chip.kind} ${chip.target}`), (key) => factsOf(key.slice(0, key.indexOf(" ")) as Kind, key.slice(key.indexOf(" ") + 1)));
    const areas: Area[] = [];
    let unread = 0;
    for (const chip of found) {
      const known = facts.get(`${chip.kind} ${chip.target}`);
      if (!known) unread += 1;
      const [, at] = place(chip.cell);
      // Each chip's facts in its own row, beside it as the range picked is beside the place they go to.
      columns.forEach(([key, , of], n) => {
        if (of === chip.kind) areas.push({ range: `${letters(column + n)}${row + at - top.current}`, values: [[asText(known?.[key.slice(of.length + 1)] ?? "")]], parse: true });
      });
    }
    // All of them as one change, undone at once.
    // Asked again where the engine turned it away while it had too many commands waiting.
    let written = false;
    for (let tries = 0; !written && tries < 3; tries++) written = await writeAreas(engine, sheet, areas).then(() => true, () => drawn().then(() => false));
    setBusy(false);
    setSaid(!written ? t("extract.notWritten") : unread ? t("extract.unread").replace("{count}", String(unread)) : "");
    ran();
  };
  return (
    <aside className="comments extract" aria-label={t("chips.extract")}>
      <div className="comments-head">
        <h2>{t("chips.extract")}</h2>
        <button className="round small" aria-label={t("comments.close")} title={t("comments.close")} onClick={onClose}><CloseIcon /></button>
      </div>
      {unread && <p className="extract-said" role="alert">{t("extract.notRead")}</p>}
      {found && !kind && (
        <div className="extract-none">
          <div className="extract-picture" aria-hidden>
            <span className="extract-typed">@P</span>
            <span className="extract-menu"><small>{t("chips.files")}</small><span><b>P</b>roject plan</span></span>
          </div>
          <p>{t("extract.how")}</p>
        </div>
      )}
      {kind && (
        <>
          <fieldset className="extract-fields">
            <legend>{t("extract.choose")}</legend>
            {offered.map(([key, label, of], at) => [
              kinds.length > 1 && offered.findIndex(([, , first]) => first === of) === at
                && <strong key={`h${of}`} className="extract-kind">{t(of === "person" ? "chips.person" : "chips.file")}</strong>,
              <label key={key} className="check-line">
                <input type="checkbox" checked={chosen.includes(key)} onChange={(event) => setChosen(event.target.checked ? [...chosen, key] : chosen.filter((one) => one !== key))} />
                {t(label)}
              </label>,
            ])}
          </fieldset>
          <label className="band-field">
            <span>{t("extract.to")}</span>
            <input value={to} onChange={(event) => setTo(event.target.value.toUpperCase())} />
          </label>
          <button type="button" className="pill primary extract-go" disabled={busy || !chosen.length || !/^[A-Z]+\d+$/u.test(to.trim())} onClick={() => void extract()}>{t("extract.go")}</button>
          {said && <p className="extract-said" role="alert">{said}</p>}
        </>
      )}
    </aside>
  );
}
