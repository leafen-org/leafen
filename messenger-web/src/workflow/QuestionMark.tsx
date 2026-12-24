// A question's kind by its mark: in the list of kinds, and beside a question on
// its form's card and in its window.
import * as I from "../icons";

const MARKS: Record<string, typeof I.Thread> = {
  short: I.TextField, long: I.Paragraph, rich_text: I.Formatting, select: I.PickOne, multi_select: I.Checklist, checkboxes: I.Checklist, radio: I.PickOne, files: I.Files,
  user: I.Person, users: I.People, channel: I.Hash, channels: I.Hash, date: I.Calendar, datetime: I.Calendar, number: I.NumberField,
};

export function QuestionMark({ type, size = 14 }: { type: string; size?: number }) {
  const Mark = MARKS[type] ?? I.TextField;
  return <Mark size={size} />;
}
