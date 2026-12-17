// Workflows to begin with ("템플릿"), each whole but for what only who makes
// it can say — which channel, which people.
import type { Word, Words } from "../words";
import { newID, type Definition, type Question, type Step } from "./model";

// A part of what a template says of itself as it is set up (Slack's sentence
// over its steps): the words it shows, and where it is set — the start, or a
// step by its place — and by which field, said set when that has a value.
export type Part = { word: Word; at: "trigger" | number; field?: string };
export type Spec = { key: string; title: Word; about: Word; make: (t: Words) => Definition; says: Word; parts: Record<string, Part> };

const form: Part = { word: "wfTplPartForm", at: 0 };
const toChannel = (at: number): Part => ({ word: "wfTplPartChannel", at, field: "channel" });
const startChannel: Part = { word: "wfTplPartChannel", at: "trigger", field: "channels" };

const line = (...elements: unknown[]) => [{ type: "rich_text", elements: [{ type: "rich_text_section", elements }] }];
const words = (text: string, bold = false) => ({ type: "text", text, ...(bold ? { style: { bold: true } } : {}) });
const value = (name: string, label: string) => ({ type: "variable", name, label });

/** What a message step after a form starts with, as Slack's: each question
 * in bold over its answer. */
export function answersMessage(t: Words, form: Step) {
  const questions = (form.inputs?.questions as Question[] | undefined) ?? [];
  if (questions.length === 0) return undefined;
  return line(...questions.flatMap((question, at) => [
    ...(at > 0 ? [words("\n")] : []),
    words(question.label, true),
    words("\n"),
    value(`${form.id}.${question.id}`, t("wfAnswerTo", { question: question.label })),
  ]));
}

// A form, and a message with every answer to it.
function asked(t: Words, title: Word, questions: [Word, Question["type"], Word[]?][], buttons?: Word): Step[] {
  const form: Step = {
    id: newID("s"),
    type: "form",
    inputs: {
      title: t(title),
      questions: questions.map(([label, type, options]) => ({ id: newID("q"), label: t(label), type, required: true, ...(options ? { options: options.map((one) => t(one)) } : {}) })),
    },
  };
  const said = (form.inputs!.questions as Question[]).flatMap((question) => [words(`\n${question.label}\n`, true), value(`${form.id}.${question.id}`, t("wfAnswerTo", { question: question.label }))]);
  const message = line(words(`${t("wfTplFrom")} `), value(`${form.id}.user`, t("wfWhoAnswered")), ...said);
  return [form, { id: newID("s"), type: "send_channel", inputs: { channel: "", message, ...(buttons ? { buttons: [{ id: newID("k"), label: t(buttons), style: "primary" }] } : {}) } }];
}

export const TEMPLATES: Spec[] = [
  {
    key: "request", title: "wfTplRequest", about: "wfTplRequestAbout", says: "wfTplRequestSays", parts: { form, channel: toChannel(1) },
    make: (t) => ({ trigger: { type: "link" }, steps: asked(t, "wfTplRequest", [["wfTplWhat", "long"], ["wfTplUrgency", "select", ["wfTplLow", "wfTplMiddle", "wfTplHigh"]], ["wfTplWhen", "date"]], "wfTplTake") }),
  },
  {
    key: "standup", title: "wfTplStandup", about: "wfTplStandupAbout", says: "wfTplStandupSays", parts: { form, channel: toChannel(1) },
    make: (t) => ({ trigger: { type: "link" }, steps: asked(t, "wfTplStandup", [["wfTplYesterday", "long"], ["wfTplToday", "long"], ["wfTplBlocked", "long"]]) }),
  },
  {
    key: "welcome", title: "wfTplWelcome", about: "wfTplWelcomeAbout", says: "wfTplWelcomeSays",
    parts: { channel: startChannel, welcome: { word: "wfTplPartWelcome", at: 0, field: "message" } },
    make: (t) => ({
      trigger: { type: "joined", channels: [] },
      steps: [{ id: newID("s"), type: "send_user", inputs: { users: ["{{trigger.user}}"], message: line(words(`${t("wfTplHello")} `), value("trigger.user", t("wfWhoJoined")), words(`\n${t("wfTplHelloMore")}`)) } }],
    }),
  },
  {
    key: "triage", title: "wfTplTriage", about: "wfTplTriageAbout", says: "wfTplTriageSays",
    parts: { channel: startChannel, emoji: { word: "wfTplPartEmoji", at: "trigger", field: "emoji" }, reply: { word: "wfTplPartReply", at: 0, field: "message" } },
    make: (t) => ({
      trigger: { type: "reaction", channels: [], emoji: "ticket", once: true },
      steps: [{ id: newID("s"), type: "reply", inputs: { to: "{{trigger.message}}", message: line(value("trigger.user", t("wfWhoReacted")), words(` ${t("wfTplTaken")}`)) } }],
    }),
  },
  {
    key: "weekly", title: "wfTplWeekly", about: "wfTplWeeklyAbout", says: "wfTplWeeklySays",
    parts: { weekly: { word: "wfTplPartWeekly", at: "trigger", field: "start" }, channel: toChannel(0) },
    make: (t) => ({
      trigger: { type: "schedule", start: "", tz: Intl.DateTimeFormat().resolvedOptions().timeZone, every: "weekly", days: ["mon"] },
      steps: [{ id: newID("s"), type: "send_channel", inputs: { channel: "", message: line(words(t("wfTplWeeklyWords"))) } }],
    }),
  },
];
