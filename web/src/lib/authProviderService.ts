import { api } from "@/api";
import type { AuthMFAChallenge, AuthProviderChoice, AuthProviderList, Session } from "@/authWire.generated";

export interface AuthProviderOption {
  provider: string;
  label: string;
  /** Its connection takes single sign-on only: the sign-in screen puts it first (SignInWays.tsx). */
  ssoOnly?: boolean;
}

interface AuthProviderTransport {
  list(): Promise<AuthProviderList>;
  startURL(provider: string): string;
  exchange(code: string, verifier?: string): Promise<Session | AuthMFAChallenge | AuthProviderChoice>;
}

const providerID = /^[a-z][a-z0-9_-]{0,31}$/;

export function createAuthProviderService(transport: AuthProviderTransport) {
  return {
    async listOptions(): Promise<AuthProviderOption[]> {
      const result = await transport.list();
      return result.providers.flatMap(({ id, name, ssoOnly }) => {
        const provider = id.trim();
        if (!providerID.test(provider)) return [];
        return [{ provider, label: name.trim() || provider, ...(ssoOnly === true ? { ssoOnly } : {}) }];
      });
    },
    /**
     * The provider's sign-in address on the server: a browser leaves for it
     * with the place it started from kept (lib/reauthReturnPath.ts), the
     * packaged app opens it in the system's browser.
     */
    startURL(provider: string): string {
      return transport.startURL(provider);
    },
    exchange(code: string, verifier?: string): Promise<Session | AuthMFAChallenge | AuthProviderChoice> {
      return transport.exchange(code, verifier);
    },
  };
}

export const authProviderService = createAuthProviderService({
  list: () => api.authProviders(),
  startURL: (provider) => api.authProviderStartURL(provider),
  exchange: (code, verifier) => api.exchangeAuthProvider(code, verifier) as Promise<Session | AuthMFAChallenge | AuthProviderChoice>,
});
