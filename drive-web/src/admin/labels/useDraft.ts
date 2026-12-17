// A label's draft as it is changed: each change is shown at once and sent
// after the one before it, and the server's answer taken when none waits.
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { Choice, Field } from "../../labels/labelsApi";
import { choiceProperties, labelAdminApi, type AdminLabel, type Change } from "./labelAdminApi";

export type Draft = ReturnType<typeof useDraft>;

export function useDraft(id: string, fail: (error: unknown) => void) {
  const [label, setLabel] = useState<AdminLabel | null>(null);
  const [gone, setGone] = useState(false);
  const [saving, setSaving] = useState<"" | "saving" | "saved">("");
  const now = useRef<AdminLabel | null>(null);
  const line = useRef<Promise<unknown>>(Promise.resolve());
  const waiting = useRef(0);
  const show = (next: AdminLabel) => {
    now.current = next;
    setLabel(next);
  };
  const load = useCallback(() => labelAdminApi.get(id).then(show, () => setGone(true)), [id]);
  useEffect(() => void load(), [load]);
  /** Does something to the label after all sent before it. */
  const after = useCallback(
    (what: () => Promise<AdminLabel | void>) => {
      waiting.current += 1;
      setSaving("saving");
      const next = line.current.then(what).then(
        (answer) => {
          waiting.current -= 1;
          if (waiting.current) return;
          if (answer) show(answer);
          setSaving("saved");
        },
        (error: unknown) => {
          waiting.current -= 1;
          setSaving("");
          fail(error);
          // What was shown didn't come to be: back to what the server has.
          if (!waiting.current) void load();
        },
      );
      line.current = next;
      return next;
    },
    [fail, load],
  );
  const edits = useMemo(() => {
    const send = (requests: Change[]) => after(() => labelAdminApi.delta(id, requests));
    const withField = (fieldId: string, change: (field: Field) => Field) => {
      if (now.current) show({ ...now.current, fields: now.current.fields.map((field) => (field.id === fieldId ? change(field) : field)) });
    };
    const order = <One extends { id: string }>(list: One[], one: string, by: number): string | undefined => {
      const at = list.findIndex((each) => each.id === one);
      // Before the one above, or before the one after the next; none, at the end.
      return by < 0 ? list[at - 1]?.id : list[at + 2]?.id;
    };
    return {
      send,
      say(change: { title?: string; description?: string; learnMoreUri?: string }) {
        const before = now.current;
        if (!before) return;
        const properties = { title: change.title ?? before.properties.title, description: change.description ?? before.properties.description ?? "" };
        const learnMoreUri = change.learnMoreUri ?? before.learnMoreUri ?? "";
        show({ ...before, properties, learnMoreUri: learnMoreUri || undefined });
        void send([{ updateLabel: { properties, learnMoreUri } }]);
      },
      field(field: Field, change: { displayName?: string; required?: boolean }) {
        const held = now.current?.fields.find((each) => each.id === field.id) ?? field;
        const properties = { displayName: change.displayName ?? held.properties.displayName, required: change.required ?? Boolean(held.properties.required) };
        withField(field.id, (each) => ({ ...each, properties }));
        void send([{ updateField: { id: field.id, properties } }]);
      },
      moveField(field: Field, by: number) {
        const properties = { displayName: field.properties.displayName, required: Boolean(field.properties.required), insertBeforeField: order(now.current?.fields ?? [], field.id, by) };
        void send([{ updateField: { id: field.id, updateMask: "insertBeforeField", properties } }]);
      },
      choice(field: Field, choice: Choice, change: Partial<Choice["properties"]>) {
        const held = now.current?.fields.find((each) => each.id === field.id)?.selectionOptions?.choices.find((each) => each.id === choice.id) ?? choice;
        const next = { ...held, properties: { ...held.properties, ...change } };
        withField(field.id, ({ selectionOptions, ...rest }) => ({
          ...rest,
          selectionOptions: selectionOptions && { ...selectionOptions, choices: selectionOptions.choices.map((one) => (one.id === choice.id ? next : one)) },
        }));
        void send([{ updateSelectionChoiceProperties: { fieldId: field.id, id: choice.id, properties: choiceProperties(next) } }]);
      },
      moveChoice(field: Field, choice: Choice, by: number) {
        const properties = { ...choiceProperties(choice), insertBeforeChoice: order(field.selectionOptions?.choices ?? [], choice.id, by) };
        void send([{ updateSelectionChoiceProperties: { fieldId: field.id, id: choice.id, updateMask: "insertBeforeChoice", properties } }]);
      },
    };
  }, [after, id]);
  return { label, gone, saving, load, after, ...edits };
}
