import { useEffect, useRef, useState, type ChangeEvent, type KeyboardEvent } from "react";
import type { GraphProperty } from "@/contentGraph";
import { buttonConfigNamed, databaseButtonLabel } from "@/lib/databaseButtonConfig";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { useTypedName } from "@/lib/typedName";

/**
 * A database button's name in the head of its "자동화 편집", a window or a
 * phone's screen: the name the button shows, saved as its field is left, the
 * property's own left alone. Another's name comes into it open, and what is
 * saved holds both ones' words (typedName.ts). Left empty, it says the name it
 * had again.
 */
export function useDatabaseButtonName({ property, current, readOnly, onSave }: {
  property: GraphProperty;
  /** The property as it is now, which a new name is saved onto. */
  current(): GraphProperty | undefined;
  readOnly: boolean;
  onSave(property: GraphProperty): void;
}) {
  const name = databaseButtonLabel(property), input = useRef<HTMLInputElement>(null);
  const [shown, setShown] = useState(name);
  const says = (words: string) => {
    if (input.current) input.current.value = words;
    setShown(words);
  };
  const named = (of: GraphProperty, words: string): GraphProperty | null => {
    const next = words.trim();
    return next && !readOnly && next !== databaseButtonLabel(of) ? { ...of, config: buttonConfigNamed(of.config, next) } : null;
  };
  const kept = useTypedName(property.id, "button", (words) => {
    const live = current() ?? property, next = named(live, words);
    if (next) onSave(next);
    else if (!words.trim()) says(databaseButtonLabel(live));
  }, (words) => {
    const next = named(property, words);
    return next && [{ kind: "upsertProperty", property: next }];
  }, { now: name, field: input });
  // Another's name in the field by now, the hook above having put it there.
  useEffect(() => { if (input.current) setShown(input.current.value); }, [name]);
  const save = () => { if (input.current) kept.saved(input.current.value); };
  return {
    /** The name as its field says it now. */
    shown,
    /** Saves what the field says, as it is left. */
    save,
    clear() {
      says("");
      kept.typed("");
    },
    field: {
      ref: input,
      defaultValue: name,
      maxLength: 100,
      readOnly,
      onChange(event: ChangeEvent<HTMLInputElement>) {
        setShown(event.currentTarget.value);
        kept.typed(event.currentTarget.value, event);
      },
      onBlur: save,
      onKeyDown(event: KeyboardEvent<HTMLInputElement>) { if (fieldEnter(event)) event.currentTarget.blur(); },
    },
  };
}
