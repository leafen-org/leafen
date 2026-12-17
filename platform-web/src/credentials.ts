// A credential an app asks its person for — a mail account's user name and
// password — is typed here, in a window the platform draws on its own page
// over the app's screen, never in the app's frame: the server seals it and
// fills it only where the app connects with it (docs/platform-apps.md
// "Credentials"). The app hears whether it was given, never what.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { element, unsaid } from "./parts";
import { withApp, wordsIn } from "./words";

type Field = { key: string; name: string; secret?: boolean };
type Credential = { key: string; name: string; help?: string; fields: Field[]; given: boolean };

/** Asks the person for one of the app's credentials; answers whether they gave it. */
export async function askCredential(app: { slug: string; name: string }, key: string, session: Session, language: string): Promise<boolean> {
  const text = wordsIn(language, "credential");
  let list: { credentials: Credential[]; enabled: boolean };
  try {
    const response = await fetchSignedIn(`/a/${app.slug}/_/credentials`, {}, session);
    if (!response.ok) return false;
    list = (await response.json()) as typeof list;
  } catch {
    return false;
  }
  const credential = list.credentials.find((each) => each.key === key);
  if (!credential) return false;
  let given = credential.given;
  const title = withApp(text.title, app.name).replaceAll("{name}", credential.name);
  const card = element("dialog", undefined, "card window");
  card.dataset.credential = key;
  card.setAttribute("aria-label", title);
  const said = element("p", "", "problem");
  said.setAttribute("role", "alert");
  const form = element("form", undefined, "fields");
  const inputs = credential.fields.map((field) => {
    const label = element("label", field.name);
    const input = element("input");
    input.type = field.secret ? "password" : "text";
    input.name = field.key;
    input.autocomplete = "off";
    input.spellcheck = false;
    input.required = true;
    input.disabled = !list.enabled;
    label.append(input);
    return { field, input, label };
  });
  const save = element("button", text.save, "first");
  const cancel = element("button", text.cancel);
  save.type = "submit";
  cancel.type = "button";
  save.disabled = !list.enabled;
  const acts = element("div", undefined, "acts");
  acts.append(save, cancel);
  if (given) {
    const remove = element("button", text.remove);
    remove.type = "button";
    remove.addEventListener("click", async () => {
      remove.disabled = true;
      const response = await fetchSignedIn(`/a/${app.slug}/_/credentials/${encodeURIComponent(key)}`, { method: "DELETE" }, session).catch(() => null);
      if (response?.ok) {
        given = false;
        card.close();
      } else {
        said.textContent = text.failed;
        remove.disabled = false;
      }
    });
    acts.append(remove);
  }
  if (!list.enabled) said.textContent = text.off;
  form.append(...inputs.map((each) => each.label), said, acts);
  card.append(element("h2", title), ...(credential.help ? [element("p", credential.help)] : []), element("p", withApp(text.lead, app.name), "muted"), form);
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    save.disabled = true;
    said.textContent = "";
    try {
      const response = await fetchSignedIn(`/a/${app.slug}/_/credentials/${encodeURIComponent(key)}`, {
        method: "PUT", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ values: Object.fromEntries(inputs.map(({ field, input }) => [field.key, input.value])) }),
      }, session);
      if (!response.ok) {
        const body = (await response.json().catch(() => ({}))) as { error?: string };
        said.textContent = body.error === "credentials_off" ? text.off : body.error === "credential_invalid" ? text.invalid : unsaid(body.error ?? "", text.failed);
        save.disabled = false;
        return;
      }
      given = true;
      card.close();
    } catch {
      said.textContent = text.unreachable;
      save.disabled = false;
    }
  });
  cancel.addEventListener("click", () => card.close());
  return new Promise((done) => {
    card.addEventListener("close", () => {
      // What was typed leaves the page with the window.
      for (const { input } of inputs) input.value = "";
      card.remove();
      done(given);
    });
    document.body.append(card);
    card.showModal();
    inputs[0]?.input.focus();
  });
}
