import { authErrorCodes } from "@/authWire.generated";

/** What a mail that wasn't sent says to check, by the step the server says failed (workspaceSettingsDialog). */
export const SMTP_FAILURE_TEXT: Record<string, string> = {
  [authErrorCodes.emailServerUnreachable]: "emailProviderTestUnreachable",
  [authErrorCodes.emailServerTimeout]: "emailProviderTestTimeout",
  [authErrorCodes.emailEncryptionFailed]: "emailProviderTestEncryption",
  [authErrorCodes.emailSignInRefused]: "emailProviderTestSignIn",
  [authErrorCodes.emailSignInRequired]: "emailProviderTestSignInRequired",
  [authErrorCodes.emailRelayRefused]: "emailProviderTestRelayRefused",
  [authErrorCodes.emailSenderRefused]: "emailProviderTestSender",
  [authErrorCodes.emailRecipientRefused]: "emailProviderTestRecipientRefused",
};
