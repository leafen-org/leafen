// Tools › Accessibility, as the original's: its window turns screen reader support on or off for
// the kind of file it is in (screenReader.tsx).
import type { Kind } from "../engine";
import { screenReaderOn, setScreenReader } from "../screenReader";
import type { Line } from "./types";

export const accessibilityLine = (kind: Kind): Line => ({
  label: "tools.accessibilitySettings",
  do: (doing) => doing.ask({
    title: "reader.settings",
    press: "ask.ok",
    fields: [{ name: "screenReader", label: "reader.turnOn", kind: "check", value: String(screenReaderOn(kind)) }],
    then: ({ screenReader }) => setScreenReader(kind, screenReader === "true"),
  }),
});
