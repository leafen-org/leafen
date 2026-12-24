// The canvases one can start from without anyone here having made them: each a
// name, what it is for and what it holds, the messenger's own words in the
// reader's language. What one holds is written in a few kinds of line — a
// heading ("## "), a checklist's item ("- [ ] "), a list's item ("- ") and
// words — the same markdown canvases.create takes, and drawn before it is used
// as the canvas's own parts draw it (CanvasRead.tsx).
import { acted } from "../act";
import type { SlackAnswer } from "../api";
import type { Word, Words } from "../words";

type BuiltIn = { key: string; title: Word; about: Word; body: Word };

const PREFIX = "builtin:";

export const CANVAS_TEMPLATES: BuiltIn[] = [
  { key: `${PREFIX}onboarding`, title: "ctplOnboarding", about: "ctplOnboardingAbout", body: "ctplOnboardingBody" },
  { key: `${PREFIX}newsletter`, title: "ctplNewsletter", about: "ctplNewsletterAbout", body: "ctplNewsletterBody" },
  { key: `${PREFIX}away`, title: "ctplAway", about: "ctplAwayAbout", body: "ctplAwayBody" },
  { key: `${PREFIX}benefits`, title: "ctplBenefits", about: "ctplBenefitsAbout", body: "ctplBenefitsBody" },
  { key: `${PREFIX}incident`, title: "ctplIncident", about: "ctplIncidentAbout", body: "ctplIncidentBody" },
  { key: `${PREFIX}product`, title: "ctplProduct", about: "ctplProductAbout", body: "ctplProductBody" },
];

/** One of ours, by the key a gallery picks it by; none for a canvas made here. */
export const builtInCanvas = (key: string): BuiltIn | undefined => (key.startsWith(PREFIX) ? CANVAS_TEMPLATES.find((one) => one.key === key) : undefined);

const escaped = (text: string) => text.replace(/[&<>"]/g, (one) => `&#${one.charCodeAt(0)};`);

/** What one holds as the canvas's own HTML, a run of items one list. */
export function builtInHTML(t: Words, one: BuiltIn): string {
  let html = "";
  let open = "";
  const close = () => {
    if (open) html += "</ul>";
    open = "";
  };
  for (const line of t(one.body).split("\n")) {
    const kind = line.startsWith("## ") ? "h2" : line.startsWith("- [ ] ") ? "check" : line.startsWith("- ") ? "item" : "p";
    const words = escaped(line.slice({ h2: 3, check: 6, item: 2, p: 0 }[kind]));
    const list = kind === "check" ? '<ul data-type="taskList">' : kind === "item" ? "<ul>" : "";
    if (list !== open) close();
    if (list && !open) html += (open = list);
    if (kind === "h2") html += `<h2>${words}</h2>`;
    else if (kind === "check") html += `<li data-type="taskItem" data-checked="false"><p>${words}</p></li>`;
    else if (kind === "item") html += `<li><p>${words}</p></li>`;
    else if (words) html += `<p>${words}</p>`;
  }
  close();
  return html;
}

/**
 * A canvas from a template, as "템플릿 사용" makes one: a copy of one made
 * here, or ours written anew — tabbed in a conversation, or filling a canvas
 * in place (into), as the empty canvas's "템플릿 찾아보기" does. Answers what
 * the server said, the canvas's ID in canvas_id.
 */
export async function canvasFromTemplate(t: Words, template: string, where: { channel?: string; into?: string } = {}): Promise<SlackAnswer> {
  const one = builtInCanvas(template);
  const channel: Record<string, string> = where.channel ? { channel_id: where.channel } : {};
  if (!one) return acted("canvases.copy", { canvas_id: template, ...channel, ...(where.into ? { into: where.into } : {}) });
  const markdown = { type: "markdown", markdown: t(one.body) };
  if (!where.into) return acted("canvases.create", { title: t(one.title), document_content: JSON.stringify(markdown), ...channel });
  const edit = (change: Record<string, unknown>) => acted("canvases.edit", { canvas_id: where.into!, changes: JSON.stringify([change]) });
  const renamed = await edit({ operation: "rename", title_content: { type: "markdown", markdown: t(one.title) } });
  if (!renamed.ok) return renamed;
  const filled = await edit({ operation: "replace", document_content: markdown });
  return filled.ok ? { ...filled, canvas_id: where.into } : filled;
}
