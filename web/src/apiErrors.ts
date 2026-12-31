import { messageWithDiagnosticReference } from "./lib/diagnosticTrace";
import { captureErrorFactoryCaller } from "./lib/safeErrorLog";
import type { AccountDeletionKeeping } from "./authWire.generated";

// The failures a request to the server ends in: one the server answered,
// with its code and what its body names beside it, and one it never
// answered. The transport (apiTransport.ts) makes them, and hands them on
// under its own name.

export class LeafenApiError extends Error {
  /** How long the server asked to wait before trying again, in seconds (its Retry-After). */
  retryAfter?: number;
  /** For a refusal from what another server answered (a backup place): that answer, and its common cause. */
  reason?: string;
  causeKey?: string;
  /** The ID of the thing a refusal names (the server's error target), when it names one. */
  targetId?: string;
  /** The request's fields a refusal names (the server's error fields), by name, when it names any. */
  fields?: string[];
  /** For an account deletion a service refuses: the service, why, and what it says (the server's error keeping). */
  keeping?: AccountDeletionKeeping;
  /** Where what was asked for is on another server by now, when the server says so (the server's error movedTo). */
  movedTo?: string;

  constructor(
    readonly code: string,
    readonly status: number,
    readonly reference: string,
    message: string,
    cause?: unknown,
  ) {
    super(messageWithDiagnosticReference(message, reference), { cause });
    this.name = "LeafenApiError";
    captureErrorFactoryCaller(this, LeafenApiError);
  }
}

export class LeafenTransportError extends Error {
  readonly code = "LEAFEN_TRANSPORT_UNAVAILABLE" as const;
  readonly status: undefined = undefined;

  constructor(readonly reference: string, cause: unknown) {
    super(messageWithDiagnosticReference("Leafen server response unavailable.", reference), { cause });
    this.name = "LeafenTransportError";
    captureErrorFactoryCaller(this, LeafenTransportError);
  }
}

export type ErrorEnvelope = {
  error?: {
    code?: unknown;
    reference?: unknown;
    reason?: unknown;
    cause?: unknown;
    target?: { id?: unknown };
    fields?: unknown;
    keeping?: unknown;
    movedTo?: unknown;
  };
};
