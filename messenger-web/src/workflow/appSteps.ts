// The steps the workspace's apps do in people's workflows, beside the
// messenger's own: read with what the apps offer, each its app's kind of step.
import type { AppStep, AppStepParameter as Parameter } from "../appsWire.generated";
import type { Category, Field, Kind } from "./model";

export type { AppStep };
type AppKind = Kind & { category: string; gives: Parameter[]; image?: string; app: string };

let kinds = new Map<string, AppKind>();
let categories: Category[] = [];

const FIELDS: Record<string, Field["kind"]> = { user: "person", channel: "channel", group: "group", canvas: "canvas", list: "list", boolean: "switch" };
const fieldOf = (one: Parameter): Field => ({ name: one.name, word: "wfStep", label: one.title, note: one.hint, example: one.description, kind: FIELDS[one.value_type] ?? "line", must: one.is_required });

/** Takes the steps the apps offer now. */
export function offerAppSteps(steps: AppStep[]) {
  kinds = new Map(steps.map((step) => [step.type, {
    type: step.type, word: "wfStep", label: step.title, note: step.description, fields: step.input_parameters.map(fieldOf), image: step.image, app: step.app_name,
    category: `app:${step.app_id}`, gives: step.output_parameters,
  }]));
  const apps = new Map(steps.map((step) => [step.app_id, step]));
  categories = [...apps.values()].map((app) => ({
    key: `app:${app.app_id}`, word: "wfStep", label: app.app_name, image: app.image, kinds: steps.filter((step) => step.app_id === app.app_id).map((step) => kinds.get(step.type)!),
  }));
}

export const appKind = (type: string) => kinds.get(type);
export const appCategories = () => categories;
