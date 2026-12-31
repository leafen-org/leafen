// jsx-runtime.ts for an app served as it is written.
import * as react from "react/jsx-dev-runtime";
import { propsHeld } from "./jsx-runtime";

export { Fragment } from "react/jsx-dev-runtime";
export type { JSX } from "react/jsx-dev-runtime";

type Dev = (type: unknown, props: unknown, ...rest: unknown[]) => unknown;

export const jsxDEV: Dev = (type, props, ...rest) =>
  (react as unknown as { jsxDEV: Dev }).jsxDEV(type, propsHeld(type, props as Record<string, unknown>), ...rest);
