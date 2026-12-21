// Tools › Accessibility, as the original's: its window turns screen reader support on or off for
// the kind of file it is in (screenReader.tsx), with what it does under it and where to read more.
import { screenReaderOn, setScreenReader, type ReadKind } from "../screenReader";
import type { Line } from "./types";

const guide = "https://github.com/leafen-org/leafen/blob/main/docs/guide/office.md#screen-readers";

export const accessibilityLine = (kind: ReadKind): Line => ({
  label: "tools.accessibilitySettings",
  do: (doing) => doing.ask({
    title: "reader.settings",
    press: "ask.ok",
    fields: [{
      name: "screenReader", label: "reader.turnOn", kind: "check", value: String(screenReaderOn(kind)),
      about: "reader.about", help: { label: "reader.help", href: guide },
    }],
    further: { label: "settings.learnMore", href: guide },
    then: ({ screenReader }) => setScreenReader(kind, screenReader === "true"),
  }),
});
