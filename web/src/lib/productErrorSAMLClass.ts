import { authErrorCodes } from "@/authWire.generated";
import { enterpriseSAMLErrorCodes } from "@/enterpriseSAMLWire.generated";

// The server's SAML codes, each told by one class, in one place for every
// screen that meets them: the sign-in page a company login comes back to —
// its start and the identity provider's answer come back to /auth/callback
// with the code alone, no status — the exchange of the completion it brings,
// the company sign-in step, and an organization's domain verification. The
// SAML settings' own refusals, which name the field to fix, are the settings
// window's (lib/settingsErrors.ts). Any other code is the caller's.
export type SAMLRefusalClass =
  | "saml-account-creation-off"
  | "saml-configuration-invalid"
  | "saml-dependency-unavailable"
  | "saml-identity-denied"
  | "saml-provider-not-found"
  | "saml-response-invalid"
  | "provider-email-unverified"
  | "login-ended";

const RESPONSE_CODES: ReadonlySet<string> = new Set([
  enterpriseSAMLErrorCodes.responseInvalid, enterpriseSAMLErrorCodes.requestMismatch,
  enterpriseSAMLErrorCodes.weakAlgorithm, enterpriseSAMLErrorCodes.responseTooLarge,
  enterpriseSAMLErrorCodes.xmlTooComplex, enterpriseSAMLErrorCodes.attributesTooLarge,
  enterpriseSAMLErrorCodes.assertionCardinalityInvalid, enterpriseSAMLErrorCodes.assertionReplayed,
]);

const ENDED_CODES: ReadonlySet<string> = new Set([
  enterpriseSAMLErrorCodes.completionInvalid, enterpriseSAMLErrorCodes.completionConsumed,
  authErrorCodes.providerExchangeInvalid, authErrorCodes.providerExchangeConsumed, authErrorCodes.providerStateInvalid,
]);

export function samlRefusalClass(
  code: string,
  contextKey: string,
): SAMLRefusalClass | "organization-sso-required" | "service-failure" | null {
  const signIn = contextKey.startsWith("auth.");
  if (code === enterpriseSAMLErrorCodes.required) {
    return signIn || contextKey.startsWith("accountSecurity.") ? "organization-sso-required" : null;
  }
  // A connection's OIDC login refuses as its SAML one does; an address its provider doesn't vouch for has its own words.
  if (code === enterpriseSAMLErrorCodes.identityDenied || code === authErrorCodes.providerIdentityDenied) return "saml-identity-denied";
  if (code === authErrorCodes.providerEmailUnverified) return "provider-email-unverified";
  if (code === enterpriseSAMLErrorCodes.accountCreationOff) return "saml-account-creation-off";
  if (RESPONSE_CODES.has(code)) return "saml-response-invalid";
  if (code === enterpriseSAMLErrorCodes.unavailable) {
    if (contextKey === "enterpriseSaml.domainVerification") return "saml-dependency-unavailable";
    // A sign-in the server failed to process is its fault, said with a reference.
    return signIn ? "service-failure" : null;
  }
  if (!signIn) return null;
  // A company login address no organization's SAML sign-in answers, or one
  // turned off; an organization whose kept SAML settings can't be used: the
  // person can only ask its administrator (2026-12-03: both read "cause
  // unknown, sign in the same way again" with a reference).
  if (code === enterpriseSAMLErrorCodes.providerNotFound) return "saml-provider-not-found";
  if (code === enterpriseSAMLErrorCodes.configurationInvalid) return "saml-configuration-invalid";
  // A login through the company or a provider that took too long, was used
  // already or was begun in another browser: it starts again. No link is
  // asked for again, and the provider did its part.
  return ENDED_CODES.has(code) ? "login-ended" : null;
}
