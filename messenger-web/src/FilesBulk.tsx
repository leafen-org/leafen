// The Files tab's "파일 일괄 관리" (its list's ⚙): every file under 최근 본
// 항목, Starred and the reader's sections gets a box, a press ticks it, and a
// bar at the list's foot says how many are ticked — "선택 지우기" unticks them,
// its ✕ ends it — over "+ 새 섹션 생성" while none is, and "다음으로 이동..."
// (Starred, a section, a new one) and "모든 섹션에서 제거" once some are. Taken
// out of every section, a file stays among those opened last.
import { useState } from "react";

import "./bulk.css";

import { useFileSections } from "./FileSections";
import { MoveLines } from "./HeaderMenus";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { setListed, useMyPref } from "./myPrefs";
import { Catch } from "./Under";
import type { Words } from "./words";

/** A file's box, before its line while files are managed together. */
export function FileTick(props: { t: Words; on: boolean; name: string; onChange: () => void }) {
  return (
    <button type="button" role="checkbox" className="m-row-tick m-file-tick" aria-checked={props.on} aria-label={props.name} onClick={props.onChange}>
      {props.on && <I.Check size={12} />}
    </button>
  );
}

export function FilesBulkBar(props: { t: Words; chosen: string[]; onClear: () => void; onDone: () => void }) {
  const { t, chosen } = props;
  const [moving, setMoving] = useState(false);
  const own = useFileSections();
  const starred = useMyPref("starred_files").split(",").filter(Boolean);
  // Starred and a section of the reader's, as a file's own menu moves it.
  const star = async (on: boolean) => {
    const all = [...chosen];
    props.onClear();
    for (const id of all) await setListed("starred_files", id, on);
  };
  const move = (section: string | null) => {
    const all = [...chosen];
    props.onClear();
    own.place(all, section);
  };
  // It ends the bulk management.
  const removeAll = async () => {
    const all = [...chosen];
    props.onDone();
    own.place(all, null);
    for (const id of all.filter((one) => starred.includes(one))) await setListed("starred_files", id, false);
  };
  const here = (section: string) => chosen.length > 0 && chosen.every((id) => own.sections.find((one) => one.id === section)?.files.includes(id));
  return (
    <div className="m-bulk-bar m-files-bulk" role="region" aria-label={t("filesBulkManage")}>
      <p>
        <span>
          {t("filesBulkChosen", { count: chosen.length })}
          {chosen.length > 0 && (
            <>
              {" | "}
              <button type="button" className="m-link-button" onClick={props.onClear}>{t("bulkClear")}</button>
            </>
          )}
        </span>
        <button type="button" className="m-icon-button" aria-label={t("bulkDone")} title={t("bulkDone")} onClick={props.onDone}><I.Close size={16} /></button>
      </p>
      {chosen.length === 0 ? (
        <button type="button" className="m-outline" onClick={() => broadcast({ type: "new_file_section" })}><I.Plus size={16} /> {t("filesBulkNewSection")}</button>
      ) : (
        <>
          <span className="m-menu-holder">
            <button type="button" className="m-outline" aria-expanded={moving} onClick={() => setMoving(!moving)}><I.ArrowRight size={16} /> {t("moveTo")}</button>
            {moving && <Catch onClose={() => setMoving(false)} />}
            {moving && (
              <div className="m-menu m-move-menu m-bulk-move" role="menu">
                <MoveLines
                  t={t}
                  starred={chosen.every((id) => starred.includes(id))}
                  starredWord={t("filesStarred")}
                  newWord={t("fileSectionNew")}
                  onStar={(on) => void star(on)}
                  onDone={() => setMoving(false)}
                  move={{
                    places: own.sections.map((one) => ({ id: one.id, name: one.name, emoji: one.emoji, here: here(one.id) })),
                    onMove: move,
                    onNewSection: () => (broadcast({ type: "new_file_section", files: [...chosen] }), props.onClear()),
                  }}
                />
              </div>
            )}
          </span>
          <button type="button" className="m-outline" onClick={() => void removeAll()}><I.Trash size={16} /> {t("filesBulkRemoveAll")}</button>
        </>
      )}
    </div>
  );
}
