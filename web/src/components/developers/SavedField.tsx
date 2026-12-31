import type { InputHTMLAttributes } from "react";
import { useTypedOver } from "../../../../shared-web/src/typedOver";

/** A connection's or a token's name or description, saved as the field is left or goes: what is typed while that is under way stays. */
export function SavedField({ value, onSave, ...input }: {
  value: string; onSave(value: string): void;
} & Omit<InputHTMLAttributes<HTMLInputElement>, "value" | "onChange" | "onBlur">) {
  const [typed, setTyped, given] = useTypedOver(value, undefined, () => { save(); });
  function save() {
    const words = typed.trim();
    if (words === value || (input.required && !words)) return;
    given();
    onSave(words);
  }
  return <input {...input} value={typed} onChange={(event) => setTyped(event.currentTarget.value)} onBlur={save} />;
}
