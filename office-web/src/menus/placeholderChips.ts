// Insert › Smart chips › Placeholder chips: a chip a template leaves to be
// filled in, named for what goes there. In a Word file it is a content control
// showing that name as its placeholder, which is kept as one and which Word
// opens as one: the date's picks the date from a calendar, and what is typed in
// the others takes the name's place; pressed, a person's or a file's opens the
// box to choose one by (useChipWindows.tsx).
import { t, type MessageKey } from "../i18n";
import { chipTags } from "./chipColumns";
import { dateFormat } from "./dateFormat";
import type { Do, Line } from "./types";

const placeholder = (command: string, name: MessageKey, more: () => object = () => ({})): Do => async (doing) => {
  await doing.run(command, more());
  await doing.run("developer.properties", { placeholder: t(name) });
};

export const placeholderChips: Line[] = [
  { label: "insert.placeholderDate", do: placeholder("developer.datePicker", "insert.placeholderDate", () => ({ format: dateFormat() })) },
  { label: "insert.placeholderPerson", do: placeholder("developer.plainText", "insert.placeholderPerson", () => ({ tag: chipTags.person })) },
  { label: "insert.placeholderFile", do: placeholder("developer.plainText", "insert.placeholderFile", () => ({ tag: chipTags.file })) },
];
