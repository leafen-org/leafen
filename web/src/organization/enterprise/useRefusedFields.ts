import { type RefObject, useEffect, useState } from "react";

import type { EnterpriseActionResult } from "./EnterpriseActionFeedback";

/**
 * Which of a settings dialog's fields its last refused save is about, by the
 * refusal's code (fieldsOf): each is marked invalid, ringing red once the
 * focus leaves it, the reason stands under the first, which takes the focus,
 * as the server settings' fields and the first setup's do; a field's mark
 * goes once it is changed. A refusal of no field stays in the box under the
 * form (boxed).
 */
export function useRefusedFields<F extends string>(
  scope: RefObject<HTMLElement | null>,
  result: EnterpriseActionResult,
  action: string,
  fieldsOf: (code: string) => readonly F[],
) {
  const all = result.action === action && result.error ? fieldsOf(result.code ?? "") : [];
  // The fields changed since this refusal, which no longer carry it.
  const [changed, setChanged] = useState<{ of: EnterpriseActionResult; fields: F[] }>({ of: result, fields: [] });
  const fixed = changed.of === result ? changed.fields : [];
  const refused = all.filter((field) => !fixed.includes(field));
  const first = all.length > 0;
  useEffect(() => {
    if (first) scope.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
  }, [result, first, scope]);
  return {
    refused,
    boxed: all.length ? { ...result, action: "" } : result,
    changedField: (field: F) => {
      if (refused.includes(field)) setChanged((now) => ({ of: result, fields: [...(now.of === result ? now.fields : []), field] }));
    },
  };
}
