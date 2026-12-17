// Data › Data extraction, as the original's side sheet: with people or file
// chips picked, which of their facts to draw out and where to, and Extract;
// with none, how chips come to be there; with chips of both kinds, each
// kind's facts, each fact in a column of its own. A sheet's chip is a link
// (menus/smartChips.ts), so its facts are the drive's: a person's name and
// address, a file's name, owner, times and type. They go in as values, as an
// Excel file keeps them.
import { useCallback, useEffect, useState } from "react";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { CloseIcon } from "@leafen/shared-web/icons";
import { together } from "./engineCalls";
import { t, type MessageKey } from "./i18n";
import { fileIdOf, personOf } from "./menus/chipSources";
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

async function factsOf(found: Found): Promise<Facts> {
  if (found.kind === "person") {
    const email = decodeURIComponent(found.target.replace(/^mailto:/iu, ""));
    const person = await personOf(email);
    return { name: person?.name ?? "", email };
  }
  const answer = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileIdOf(found.target) ?? "")}?fields=name,mimeType,createdTime,modifiedTime,owners(displayName),lastModifyingUser(displayName)`).catch(() => null);
  type File = { name?: string; mimeType?: string; createdTime?: string; modifiedTime?: string; owners?: { displayName?: string }[];
    lastModifyingUser?: { displayName?: string } };
  const file: File = answer?.ok ? ((await answer.json()) as File) : {};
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
  const [chosen, setChosen] = useState<string[]>([]);
  const [to, setTo] = useState("");
  const [busy, setBusy] = useState(false);
  const read = useCallback(async () => {
    const { selection = "A1" } = ((await engine("document.inspect", {}).catch(() => null)) ?? {}) as { selection?: string };
    const [from, last = from] = selection.split(",")[0].split(":");
    const [c1, r1] = place(from);
    const [c2, r2] = place(last);
    const cells: string[] = [];
    for (let row = Math.min(r1, r2); row <= Math.max(r1, r2) && cells.length < 1000; row++)
      for (let col = Math.min(c1, c2); col <= Math.max(c1, c2) && cells.length < 1000; col++) cells.push(`${letters(col)}${row}`);
    const links: Found[] = [];
    for (const cell of cells) {
      const { hyperlink } = ((await engine("cell.get", { cell }).catch(() => null)) ?? {}) as { hyperlink?: { target?: string } | null };
      const target = hyperlink?.target ?? "";
      if (/^mailto:/iu.test(target)) links.push({ cell, kind: "person", target });
      else if (fileIdOf(target)) links.push({ cell, kind: "file", target });
    }
    setFound(links);
    // Beside the chips, in the first column past what is picked.
    setTo(`${letters(Math.max(c1, c2) + 1)}${Math.min(r1, r2)}`);
  }, [engine]);
  useEffect(() => void read(), [read, seen]);

  // The kinds of chips picked, in the order the original lists them, and each one's facts by "kind.field".
  const kinds = (["person", "file"] as Kind[]).filter((one) => found?.some((chip) => chip.kind === one));
  const kind: Kind | null = kinds[0] ?? null;
  const offered = kinds.flatMap((one) => fields[one].map(([field, label]): [string, MessageKey, Kind] => [`${one}.${field}`, label, one]));
  const extract = async () => {
    if (!found?.length || !kind || !chosen.length) return;
    setBusy(true);
    const [column, row] = place(to);
    const [, first] = place(found[0].cell);
    const columns = offered.filter(([key]) => chosen.includes(key));
    const writes: [string, object][] = [];
    for (const chip of found) {
      const facts = await factsOf(chip);
      const [, at] = place(chip.cell);
      columns.forEach(([key, , of], n) => {
        if (of === chip.kind) writes.push(["cell.set", { cell: `${letters(column + n)}${row + at - first}`, input: asText(facts[key.slice(of.length + 1)] ?? "") }]);
      });
    }
    await together({ execute: engine }, writes).catch(() => undefined);
    setBusy(false);
    ran();
  };
  return (
    <aside className="comments extract" aria-label={t("chips.extract")}>
      <div className="comments-head">
        <h2>{t("chips.extract")}</h2>
        <button className="round small" aria-label={t("comments.close")} title={t("comments.close")} onClick={onClose}><CloseIcon /></button>
      </div>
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
        </>
      )}
    </aside>
  );
}
