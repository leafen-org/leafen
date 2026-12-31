import type { FormViewConfiguration } from "@/formWire.generated";
import { mergeTitleValues } from "./titleMerge";
import type { NativeFormSave } from "./formSaveEntry";

// A form's title, its description, a question's name and what it says once
// answered, two people wrote at once, keep both ones' words, as a page's
// title does (titleMerge.ts). The server refuses a save whose words were
// typed on others than the form holds by now (form_save_merge.go), and they
// go again from here over what it holds; all else of the save it puts on the
// form as it stands.

const FORM_WORDS = ["title", "description"] as const;
const SUBMIT_WORDS = ["buttonLabel", "confirmationTitle", "confirmationBody"] as const;
const QUESTION_WORDS = ["label", "description", "checkboxLabel"] as const;

/** A save refused for its words, with both ones' over what the form holds (`held`); one with none of them changed there goes as the later writer's. */
export function formWordsOver(save: NativeFormSave, held: FormViewConfiguration): NativeFormSave {
  if (!save.base) return save;
  let met = false;
  /** One part's words, and what they are typed on by now, where another wrote in them too. */
  const over = <Key extends string>(keys: readonly Key[], base: Partial<Record<Key, string>>, mine: Partial<Record<Key, string>>, theirs: Partial<Record<Key, string>>) => {
    const words: Partial<Record<Key, string>> = {}, on: Partial<Record<Key, string>> = {};
    for (const key of keys) {
      const [was, here, there] = [base[key] ?? "", mine[key] ?? "", theirs[key] ?? ""];
      if (here === was || there === was || here === there) continue;
      met = true;
      words[key] = mergeTitleValues({ title: was }, { title: here }, { title: there }, !save.overSent).title;
      on[key] = there;
    }
    return { words, on };
  };
  const { form, base } = save, look = over(FORM_WORDS, base.form, form, held), submit = over(SUBMIT_WORDS, base.form.submit, form.submit, held.submit);
  const asked = new Map(form.questions.flatMap((question) => {
    const was = base.form.questions.find(({ id }) => id === question.id), now = held.questions.find(({ id }) => id === question.id);
    return was && now ? [[question.id, over(QUESTION_WORDS, was, question, now)] as const] : [];
  }));
  const joined = (part: "words" | "on", to: FormViewConfiguration): FormViewConfiguration => ({ ...to, ...look[part], submit: { ...to.submit, ...submit[part] },
    questions: to.questions.map((question) => ({ ...question, ...asked.get(question.id)?.[part] })) });
  const { joinsWords: _joins, ...typedOn } = base;
  return { ...save, form: joined("words", form), base: { ...typedOn, form: joined("on", base.form), ...(met ? { joinsWords: true } : {}) } };
}
