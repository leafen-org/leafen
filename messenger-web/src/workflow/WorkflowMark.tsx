// A workflow's picture, or its sign while it has none.
import * as I from "../icons";
import type { Workflow } from "./model";

export function WorkflowMark({ workflow, size }: { workflow: Pick<Workflow, "image">; size: number }) {
  if (workflow.image) return <img className="m-avatar m-avatar-photo" src={workflow.image} alt="" width={size} height={size} aria-hidden="true" />;
  return <span className="m-wf-picture" style={{ width: size, height: size }} aria-hidden="true"><I.Workflow size={size * 0.6} /></span>;
}
