import { User, UserManager, WebStorageStateStore } from "oidc-client-ts";

const issuer = import.meta.env.VITE_OIDC_ISSUER as string | undefined;
const clientId = import.meta.env.VITE_OIDC_CLIENT_ID as string | undefined;
const redirectUri = (import.meta.env.VITE_OIDC_REDIRECT_URI as string | undefined) ?? window.location.origin;
const postLogoutRedirectUri = (import.meta.env.VITE_OIDC_POST_LOGOUT_REDIRECT_URI as string | undefined) ?? redirectUri;

function manager(): UserManager {
  if (!issuer || !clientId) throw new Error("OIDC issuer and client ID must be configured");
  return new UserManager({
    authority: issuer,
    client_id: clientId,
    redirect_uri: redirectUri,
    post_logout_redirect_uri: postLogoutRedirectUri,
    response_type: "code",
    scope: "openid profile",
    automaticSilentRenew: false,
    loadUserInfo: false,
    userStore: new WebStorageStateStore({ store: window.sessionStorage }),
    stateStore: new WebStorageStateStore({ store: window.sessionStorage })
  });
}

let instance: UserManager | undefined;
function oidc(): UserManager {
  instance ??= manager();
  return instance;
}

export async function signIn(): Promise<void> {
  await oidc().signinRedirect();
}

export async function signOut(): Promise<void> {
  await oidc().signoutRedirect();
}

// React StrictMode mounts twice in development. Consume each callback just once.
let callback:Promise<User>|undefined;
export async function loadAuthenticatedUser(): Promise<User | null> {
  const client = oidc();
  if (window.location.search.includes("code=") || window.location.search.includes("error=")) {
    const user = await (callback ??= client.signinRedirectCallback());
    window.history.replaceState({}, document.title, window.location.pathname);
    return user;
  }
  const user = await client.getUser();
  if (user?.expired) {
    await client.removeUser();
    return null;
  }
  return user;
}
