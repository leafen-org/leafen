// What the reader hears of an item and their reminder about it, in the item's
// menu: "알림 받기" (none) or "알림 켬" with what is heard — all their activity
// on it, its comments, its fields' updates or none — and "이에 대한 리마인더
// 받기", or "리마인더 편집" with when it is due, a to-do of the item at a time
// picked, or one of their own ("사용자 지정..."), or none.
import { useEffect, useState, type ReactNode } from "react";

import { act } from "../act";
import { callMethod } from "../api";
import { CustomTime } from "../CustomTime";
import * as I from "../icons";
import { reminderChoices } from "../schedule";
import { Submenu, SubmenuRow } from "../Submenu";
import type { TodoObject } from "../todosWire.generated";
import { fromNow } from "../useTodos";
import type { Word } from "../words";
import { useList } from "./Cell";
import type { Item } from "./model";

const LEVELS: [string, Word][] = [["all", "itemNotifyAll"], ["comments", "itemNotifyComments"], ["fields", "itemNotifyFields"], ["none", "itemNotifyNone"]];

type Notes = {
  level: string;
  reminder?: { id: string; due?: number };
  setLevel: (level: string) => void;
  remind: (due: Date | null) => void;
  askTime: () => void;
  // The window asking for a time of one's own, when it is open.
  asking: ReactNode;
};

/** What the reader hears of an item and their reminder about it, read as its menu opens. */
export function useItemNotes(item: string, done: () => void): Notes {
  const list = useList();
  const { t } = list;
  // The reader's reminder about it is their to-do of it, as todos.list has one.
  const [known, setKnown] = useState<{ level: string; reminder?: TodoObject } | null>(null);
  const [custom, setCustom] = useState(false);
  useEffect(() => {
    let alive = true;
    void callMethod("subscriptions.listRecord.get", { list_id: list.id, id: item }).then((answer) => {
      if (alive && answer.ok) setKnown({ level: String(answer.level), reminder: answer.reminder as TodoObject | undefined });
    });
    return () => {
      alive = false;
    };
  }, [item, list.id]);
  const reminder = known?.reminder && { id: known.reminder.id, due: known.reminder.date_due };
  const remind = (due: Date | null) => {
    if (due) void act("todos.create", { file_id: list.id, record_id: item, date_due: String(Math.floor(due.getTime() / 1000)) });
    else if (reminder) void act("todos.update", { todo_id: reminder.id, date_due: "0" });
  };
  return {
    level: known?.level ?? "",
    reminder,
    setLevel: (level) => void act("subscriptions.listRecord.set", { list_id: list.id, id: item, level }),
    remind,
    askTime: () => setCustom(true),
    asking: custom && (
      <CustomTime
        t={t}
        language={list.language}
        title={t("reminderTitle")}
        reminder
        onClose={done}
        onPick={(due) => {
          done();
          remind(due);
        }}
      />
    ),
  };
}

type RowProps = { notes: Notes; open: boolean; onOpen: () => void; onClose: () => void };

/** A row of two lines that opens a submenu: what it is and what it is now. */
function TwoLines(props: RowProps & { title: string; now: string; children: ReactNode }) {
  return (
    <SubmenuRow open={props.open} onOpen={props.onOpen} onClose={props.onClose} row={<><span className="m-menu-two"><span>{props.title}</span><small>{props.now}</small></span><I.CaretRight size={14} /></>}>
      <Submenu>{props.children}</Submenu>
    </SubmenuRow>
  );
}

/** "알림 받기 / 알림 켬" and what is heard. */
export function NotifyRow(props: RowProps) {
  const { t } = useList();
  const { level, setLevel } = props.notes;
  const word = LEVELS.find(([value]) => value === level)?.[1];
  return (
    <TwoLines {...props} title={t(level && level !== "none" ? "itemNotifyOn" : "itemNotifyOff")} now={word ? t(word) : ""}>
      {LEVELS.map(([value, words]) => (
        <button key={value} type="button" role="menuitemradio" aria-checked={level === value} onClick={(event) => (event.stopPropagation(), props.onClose(), setLevel(value))}>
          <span className="m-menu-check">{level === value && <I.Check size={14} />}</span>
          <span>{t(words)}</span>
        </button>
      ))}
    </TwoLines>
  );
}

/** "이에 대한 리마인더 받기", or "리마인더 편집" and when it is due. */
export function RemindRow(props: RowProps & { item: Item }) {
  const list = useList();
  const { t } = list;
  const { reminder, remind, askTime } = props.notes;
  const due = reminder?.due;
  const pick = (run: () => void) => (event: React.MouseEvent) => (event.stopPropagation(), props.onClose(), run());
  const choices = (
    <>
      {reminderChoices(t, list.language).map(([label, at]) => (
        <button key={label} type="button" role="menuitem" onClick={pick(() => remind(at))}><span>{label}</span></button>
      ))}
      <button type="button" role="menuitem" onClick={(event) => (event.stopPropagation(), askTime())}><span>{t("customEllipsis")}</span></button>
      {due !== undefined && (
        <>
          <div className="m-menu-line" role="separator" />
          <button type="button" role="menuitem" onClick={pick(() => remind(null))}><span>{t("clearReminder")}</span></button>
        </>
      )}
    </>
  );
  if (due === undefined)
    return (
      <SubmenuRow open={props.open} onOpen={props.onOpen} onClose={props.onClose} row={<><span>{t("activityRemind")}</span><I.CaretRight size={14} /></>}>
        <Submenu>{choices}</Submenu>
      </SubmenuRow>
    );
  return <TwoLines {...props} title={t("editReminder")} now={t("dueLine", { when: fromNow(list.language, due) })}>{choices}</TwoLines>;
}
