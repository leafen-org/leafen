// A presentation's motion, as its side sheet shows and changes it (MotionPanel.tsx): how the slide shown comes in, and
// what is animated on it, in the order it is played. The engine lists the transitions and the effects it has; each is
// said in the screen's words here, and one it lists that has none yet by the engine's own.
import { together, type Call } from "../engineCalls";
import { t, type MessageKey } from "../i18n";

type Engine = (command: string, params?: object) => Promise<unknown>;
export type EffectClass = "entrance" | "emphasis" | "exit" | "path" | "media";
export type Start = "onClick" | "withPrevious" | "afterPrevious";
/** The animation an object is given at first. */
export const newAnimation = { effect: "appear", class: "entrance", start: "onClick" };
export type Transition = { kind: string; option: string; durationMs: number };
/** One thing animated, as the engine keeps it. */
export type Effect = {
  shape: number; class: EffectClass; effect: string; option: string; start: Start; durationMs: number; delayMs: number; textBuild: string; paragraph: number | null;
  trigger: number | null; repeat: number; rewind: boolean;
};
type Shape = { id: number; name: string; text?: string; shapes?: Shape[]; children?: Shape[] };
export type Motion = { slide: number; slides: number; transition: Transition | null; effects: Effect[]; shapes: Map<number, Shape>; chosen: number[] };

/** The motion of the slide shown, and the objects chosen on it. */
export async function motionNow(engine: Engine): Promise<Motion> {
  const { selection, slides } = (await engine("document.inspect")) as { selection: { slide: number; shapes: number[] }; slides: unknown[] };
  const { transition, animations, shapes } = (await engine("slide.inspect", { index: selection.slide })) as { transition: Transition | null; animations: Effect[]; shapes: Shape[] };
  const byId = new Map<number, Shape>();
  const keep = (list: Shape[] = []): void => list.forEach((shape) => (byId.set(shape.id, shape), keep(shape.shapes ?? shape.children)));
  keep(shapes);
  return { slide: selection.slide, slides: slides.length, transition, effects: animations, shapes: byId, chosen: selection.shapes };
}

type Listed = { id: string; label: string; options: string[] };
export type Kinds = { transitions: (Listed & { category: string; duration: number })[]; effects: (Listed & { class: EffectClass })[] };
const classes: Record<string, EffectClass> = { entr: "entrance", emph: "emphasis", exit: "exit", path: "path" };
/** The transitions and the effects the engine has. */
export async function kindsOf(engine: Engine): Promise<Kinds> {
  const [transitions, effects] = (await Promise.all([engine("transition.list"), engine("animation.list")])) as [Kinds["transitions"], (Listed & { class: string })[]];
  return { transitions, effects: effects.map((one) => ({ ...one, class: classes[one.class] ?? "path" })) };
}

/** The transitions' groups by the engine's names for them. */
export const categories: Record<string, MessageKey> = { Subtle: "motion.subtle", Exciting: "motion.exciting", "Dynamic Content": "motion.dynamic" };
export const effectClasses: [EffectClass, MessageKey][] = [["entrance", "motion.entrance"], ["emphasis", "motion.emphasis"], ["exit", "motion.exit"]];

const transitionWords: Record<string, MessageKey> = {
  none: "transition.none", morph: "transition.morph", fade: "transition.fade", push: "transition.push", wipe: "transition.wipe", split: "transition.split",
  reveal: "transition.reveal", cut: "transition.cut", randomBar: "transition.randomBar", shape: "transition.shape", uncover: "transition.uncover", cover: "transition.cover",
  flash: "transition.flash", fallOver: "transition.fallOver", drape: "transition.drape", curtains: "transition.curtains", wind: "transition.wind",
  prestige: "transition.prestige", fracture: "transition.fracture", crush: "transition.crush", peelOff: "transition.peelOff", pageCurlDouble: "transition.pageCurl",
  airplane: "transition.airplane", origami: "transition.origami", dissolve: "transition.dissolve", checker: "transition.checker", blinds: "transition.blinds",
  clock: "transition.clock", ripple: "transition.ripple", honeycomb: "transition.honeycomb", glitter: "transition.glitter", vortex: "transition.vortex",
  shred: "transition.shred", switch: "transition.switch", flip: "transition.flip", gallery: "transition.gallery", cube: "transition.cube", doors: "transition.doors",
  box: "transition.box", comb: "transition.comb", zoom: "transition.zoom", random: "transition.random", pan: "transition.pan", ferris: "transition.ferris",
  conveyor: "transition.conveyor", rotate: "transition.rotate", window: "transition.window", orbit: "transition.orbit", flythrough: "transition.flythrough",
};
/** An effect that shows a thing and the one that hides it by the same way have one name, each in its own group. */
const effectWords: Record<string, MessageKey> = {
  appear: "effect.appear", fade: "transition.fade", fly: "effect.fly", float: "effect.float", split: "transition.split", wipe: "transition.wipe", shape: "transition.shape",
  wheel: "effect.wheel", randomBars: "transition.randomBar", grow: "effect.grow", zoom: "transition.zoom", swivel: "effect.swivel", bounce: "effect.bounce",
  blinds: "transition.blinds", box: "transition.box", checkerboard: "transition.checker", circle: "effect.circle", diamond: "effect.diamond",
  dissolve: "transition.dissolve", peek: "effect.peek", strips: "effect.strips", expand: "effect.expand", rise: "effect.rise", spinner: "effect.spinner",
  pulse: "effect.pulse", colorPulse: "effect.colourPulse", teeter: "effect.teeter", spin: "effect.spin", growShrink: "effect.growShrink",
  desaturate: "effect.desaturate", darken: "effect.darken", lighten: "effect.lighten", transparency: "effect.transparency", objectColor: "effect.objectColour",
  complementaryColor: "effect.complementary", lineColor: "effect.lineColour", fillColor: "effect.fillColour", fontColor: "effect.fontColour",
  underline: "format.underline", boldFlash: "effect.boldFlash", wave: "effect.wave",
  disappear: "effect.disappear", flyOut: "effect.flyOut", shrinkTurn: "effect.shrinkTurn", sinkDown: "effect.sinkDown", contract: "effect.contract",
};
export const transitionName = ({ id, label }: Pick<Listed, "id" | "label">): string => (Object.hasOwn(transitionWords, id) ? t(transitionWords[id]) : label);
export function effectName({ id, label, class: of }: Pick<Listed, "id" | "label"> & { class: EffectClass }): string {
  if (of === "path") return t("motion.path");
  if (of === "media") return t("motion.media");
  const word = effectWords[id] ?? effectWords[id.replace(/Out$/u, "")];
  return word ? t(word) : label;
}
/** The words a transition is found by in the menus' search. */
export const transitionKeys = Object.values(transitionWords);

type Side = "l" | "r" | "t" | "b" | "lt" | "rt" | "lb" | "rb";
const from = (side: Side): MessageKey => `motion.from.${side}`;
const to = (side: Side): MessageKey => `motion.to.${side}`;
/** The transitions that move: their option is the way they go, so that one going left comes from the right. */
const moving = new Set(["push", "wipe", "cover", "uncover", "pan", "vortex", "cube", "box", "rotate", "orbit", "gallery", "conveyor", "ferris", "switch", "flip"]);
const goes: Record<string, Side> = { l: "r", r: "l", u: "b", d: "t", lu: "rb", ru: "lb", ld: "rt", rd: "lt" };
const plain: Record<string, MessageKey> = { horz: "motion.horizontal", vert: "motion.vertical", in: "motion.inward", out: "motion.outward", l: "format.left", r: "format.right" };
const sided: Record<string, Side> = { l: "l", r: "r", t: "t", b: "b", lt: "lt", rt: "rt", lb: "lb", rb: "rb" };
const headed: Record<string, Side> = { u: "t", d: "b", lu: "lt", ru: "rt", ld: "lb", rd: "rb" };

/** The ways a transition may go, each with its words; none where it has one way, or ways that are no direction. */
export const transitionWays = ({ id, options }: Listed): [string, string][] =>
  allNamed(options, (option) => (moving.has(id) ? goes[option] && from(goes[option]) : undefined) ?? plain[option]);
/** The same of an effect: what comes in comes from a side, what flies out goes to one. */
export const effectWays = ({ id, options }: Listed): [string, string][] =>
  allNamed(options, (option) => (sided[option] ? (id === "flyOut" || id === "peekOut" ? to : from)(sided[option]) : headed[option] ? to(headed[option]) : plain[option]));
function allNamed(options: string[], wordOf: (option: string) => MessageKey | undefined): [string, string][] {
  const named = options.map((option) => [option, wordOf(option)] as const);
  return named.length > 1 && named.every(([, word]) => word) ? named.map(([option, word]) => [option, t(word!)]) : [];
}

/** What is animated, to a person: its first words, or the name it has. */
export function calledOf(shape: Shape | undefined): string {
  const words = shape?.text?.trim().split(/\n/u)[0];
  return words || shape?.name || "";
}

/** Whether an effect may be given another in its place: not one of a single paragraph, which can't be put in again, nor one the slide plays a film by. */
export const changeable = ({ paragraph, class: of }: Effect): boolean => paragraph === null && of !== "media";

/**
 * Another effect in an animation's place, with all else it had. An object with one is given it at once; one with more
 * has it taken out, put in and moved to its place, as the engine changes an object's all together.
 */
export async function putEffect(engine: Engine, effects: Effect[], at: number, { id, class: of }: { id: string; class: EffectClass }): Promise<void> {
  const had = effects[at];
  const alone = effects.every((one, n) => n === at || one.shape !== had.shape);
  const made = { effect: id, class: of, ids: [had.shape], delay: had.delayMs };
  const kept = { ...(had.trigger !== null ? { trigger: had.trigger } : {}), ...(had.repeat > 1 ? { repeat: had.repeat } : {}), ...(had.rewind ? { rewind: true } : {}) };
  const calls: Call[] = alone ? [["animation.set", made]]
    : [["animation.remove", { index: at }], ["animation.add", { ...made, start: had.start }], ["animation.move", { index: effects.length - 1, to: at }]];
  if (had.textBuild !== "asOne") calls.push(["animation.options", { index: at, textBuild: had.textBuild }]);
  if (Object.keys(kept).length) calls.push(["animation.timing", { index: at, ...kept }]);
  await together({ execute: engine }, calls);
}

/**
 * Which animation of the slide's is being played, `seconds` into them all: each starts at a press, with the one before
 * it or after it; one that goes by its object's paragraphs at a press each is played once for each of its `lines`.
 */
export function playedAt(effects: Effect[], seconds: number, lines: (shape: number) => number): number | null {
  let [begun, ended, shown] = [0, 0, null as number | null];
  for (const [at, { shape, start, delayMs, durationMs, textBuild }] of effects.entries()) {
    if (start !== "withPrevious") begun = ended;
    const once = (delayMs + durationMs) / 1000;
    if (begun + delayMs / 1000 <= seconds) shown = at;
    ended = Math.max(ended, begun + once * (start === "onClick" && textBuild === "byParagraph" ? Math.max(1, lines(shape)) : 1));
  }
  return shown;
}
