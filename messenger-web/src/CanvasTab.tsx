// A canvas where it is shown: in a conversation's tab or as a page of its
// own. The editor is a good part of the messenger's weight, so it comes as a
// canvas is first opened.
import { lazy, Suspense } from "react";

import type { CanvasProps } from "./canvas/CanvasPane";
import { ScreenBoundary } from "./ScreenBoundary";

const CanvasPane = lazy(() => import("./canvas/CanvasPane"));

export function CanvasTab(props: CanvasProps) {
  return (
    <ScreenBoundary key={props.id} t={props.t}>
      <Suspense fallback={<div className="m-older" aria-busy="true" />}>
        <CanvasPane {...props} />
      </Suspense>
    </ScreenBoundary>
  );
}
