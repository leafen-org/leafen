// Insert › Building blocks of a Word file (word.ts).
import { type Doing, type Line } from "./types";
import { t } from "../i18n";
import { putTemplate, templates } from "./tableTemplates";

/**
 * Insert › Building blocks, as the original's: those made of the document alone — a meeting's notes (without the
 * calendar's meeting, which Leafen has none of), a decision log (tableTemplates.ts), a code block in a language — put in
 * as the original puts them; and More, the side sheet of them all (TemplatesPanel.tsx). The original's AI summary, email
 * draft and calendar event draft lean on services Leafen has not (no agent of its own; mail and calendar set aside),
 * and its custom building blocks on a gallery of Google's.
 */
const pasted = (html: () => string) => (doing: Doing) => doing.run("edit.paste", { html: html() });
const codeLanguages = ["C/C++", "C#", "CSS", "Dart", "Go", "HTML", "Java", "JavaScript", "JSON", "Kotlin", "PHP", "Protocol Buffer", "Python", "Rust", "Shell",
  "SQL", "Swift", "Textproto", "TypeScript", "XML"];
/** A code block in a language, or in none. */
export const codeBlock = (language: string | null) => pasted(() => `<table style="border-collapse:collapse;width:100%"><tr><td style="border:1px solid #DADCE0;padding:8px;` // check-colors: data (the document's own colours, as the original puts them in)
  + `background:#F8F9FA;font-family:'Courier New',monospace">${language ? `<span style="color:#5F6368">${language}</span><br>` : ""}&nbsp;</td></tr></table><p></p>`); // check-colors: data (the document's own colours, as the original puts them in)
/** A meeting's notes: the day's date, its attendees, notes and action items. */
export const meetingNotes = pasted(() => `<h3>${new Date().toLocaleDateString(document.documentElement.lang || undefined, { year: "numeric", month: "long", day: "numeric" })} | ${t("block.meeting")}</h3>`
  + `<p><b>${t("block.attendees")}:</b> </p><h4>${t("block.notes")}</h4><ul><li></li></ul><h4>${t("block.actions")}</h4><p>☐ </p>`);
/** The building blocks' side sheet, as the original's More. */
export const moreBlocks: Line = { label: "templates.more", do: (doing) => doing.chips?.panel("templates") };
export const blocks: Line[] = [
  { label: "block.meeting", do: meetingNotes },
  { label: "block.code", sub: [...codeLanguages.map((language): Line => ({ label: "block.code", text: language, do: codeBlock(language) })), "line",
    { label: "block.codeNone", do: codeBlock(null) }] },
  { label: "block.decisions", do: putTemplate(templates.decisions) },
  "line",
  { label: "block.custom", off: () => true },
  moreBlocks,
];
/** Insert › Table › Templates, as the original's: five tables, and More. */
export const tableTemplateLines: Line[] = [
  ...(["decisions", "review", "launches", "roadmap", "assets"] as const).map((name): Line => ({ label: templates[name].label, do: putTemplate(templates[name]) })),
  moreBlocks,
];
