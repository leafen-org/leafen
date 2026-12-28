// The app's secrets and its own accounts, in the window of its management
// (manage.ts). Each says where its value goes before it is typed; one given is
// never shown again, to anyone, only put in place of or removed.
import { listed } from "@leafen/shared-web/sentenceGap";
import { part, press, problemLine, type Managing } from "./manage";
import { element, ownWords } from "./parts";
import { withNames } from "./words";

type Field = { key: string; name: string; secret?: boolean };

/** One thing to give the app: its line, and once pressed the fields it is typed in. */
function given(managing: Managing, thing: {
  at: string; name: string; under: string[]; set: boolean; unread?: boolean; spare?: boolean; fields: Field[]; send: (values?: Record<string, string>) => Promise<unknown>;
}): HTMLElement {
  const { text } = managing;
  const row = element("li"), problem = problemLine();
  row.dataset.manage = thing.at;
  const words = element("div", undefined, "manage-words");
  words.append(ownWords(element("strong", thing.name)), element("span", thing.unread ? text.secretAnew : thing.set ? text.secretSet : thing.spare ? text.secretSpare : text.secretNone, thing.unread ? "problem" : "muted"),
    ...thing.under.filter(Boolean).map((line) => element("span", line, "muted")));
  const open = press(thing.set ? text.secretChange : text.secretGive), remove = press(text.secretRemove);
  open.dataset.at = thing.at;
  const acts = element("div", undefined, "manage-acts");
  acts.append(open, ...(thing.set ? [remove] : []));
  const form = element("form", undefined, "fields");
  form.hidden = true;
  const inputs = thing.fields.map((field) => {
    const label = element("label"), input = element("input");
    input.type = field.secret === false ? "text" : "password";
    input.autocomplete = "off";
    input.spellcheck = false;
    input.required = true;
    label.append(ownWords(element("span", field.name)), input);
    return { field, input, label };
  });
  const save = press(text.save, "first"), cancel = press(text.cancel);
  save.type = "submit";
  const formActs = element("div", undefined, "manage-acts");
  formActs.append(save, cancel);
  form.append(...inputs.map((each) => each.label), formActs);
  const typing = (on: boolean) => {
    // Saved while another field is typed in: the keys stay there.
    const elsewhere = !on && document.querySelector(":focus:not(body)") !== null && !row.contains(document.activeElement);
    form.hidden = !on;
    form.toggleAttribute("data-unsaved", on);
    acts.hidden = on;
    // What was typed leaves the page with the fields.
    if (!on) for (const { input } of inputs) input.value = "";
    if (!elsewhere) (on ? inputs[0]?.input : open)?.focus();
  };
  open.addEventListener("click", () => typing(true));
  cancel.addEventListener("click", () => { problem.textContent = ""; typing(false); });
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    managing.run([save, cancel], problem, async () => {
      await thing.send(Object.fromEntries(inputs.map(({ field, input }) => [field.key, input.value])));
      typing(false);
      await managing.again(thing.at);
    });
  });
  remove.addEventListener("click", () => managing.run([open, remove], problem, async () => {
    await thing.send();
    await managing.again(thing.at);
  }));
  row.append(words, acts, form, problem);
  return row;
}

export function secretsSection(managing: Managing): HTMLElement[] {
  const { app, text } = managing;
  if (!app.secrets.length && !app.accounts.length) return [];
  const list = element("ul", undefined, "manage-list");
  for (const secret of app.secrets) {
    list.append(given(managing, {
      at: `secret ${secret.name}`, name: secret.name, under: [withNames(text.secretTo, { to: listed(secret.to, managing.language) })], set: secret.set, unread: secret.unread, spare: secret.spare,
      fields: [{ key: "value", name: text.secretValue }], send: (values) => managing.send("admin/secret", { name: secret.name, value: values?.value ?? "" }),
    }));
  }
  for (const account of app.accounts) {
    list.append(given(managing, {
      at: `account ${account.key}`, name: account.name, under: [account.help ?? "", text.accountTo], set: account.given, unread: account.unread,
      fields: account.fields.map((field) => ({ ...field, secret: field.secret === true })), send: (values) => managing.send("admin/account", { key: account.key, ...(values ? { values } : {}) }),
    }));
  }
  return [part("secrets", text.secrets, element("p", text.secretsLead, "muted"), list)];
}
