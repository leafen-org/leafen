import type { ComponentProps } from "react";
import { useFormVisitRecorder } from "@/components/forms/useFormVisitRecorder";
import { FormView } from "./FormView";

/**
 * A form view shown in its database: its builder, or what its reader sees of
 * it — opening the form, which keeps the reader's visit to it
 * (useFormVisitRecorder). Drawn anew for each view (its key): one form's
 * builder kept as another form's tab opened held the first's changes, and
 * saved them over the second.
 */
export function VisitedFormView(props: ComponentProps<typeof FormView>) {
  useFormVisitRecorder(props.view.id);
  return <FormView {...props} />;
}
