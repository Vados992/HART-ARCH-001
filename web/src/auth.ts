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
    max_age: 0,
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
  document.documentElement.style.visibility="hidden";
  try {
    const client=oidc();
    const id_token_hint=(await client.getUser())?.id_token;
    await client.removeUser();
    await client.signoutRedirect({id_token_hint});
  } catch {
    clearLocalSession();
  }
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

// Clear the whole rendered workspace, including draft text and late responses.
function clearLocalSession() {
  document.documentElement.style.visibility="hidden";
  try { window.sessionStorage.removeItem("oidc.user:"+issuer+":"+clientId); }
  finally { window.location.replace(window.location.pathname); }
}

export function watchSession(user:User):()=>void {
  const expiry=Math.min(Date.now()+900_000,(user.expires_at ?? 0)*1000);
  let idle=Date.now()+300_000;
  let timer=0;
  const check=(event?:Event)=>{
    window.clearTimeout(timer);
    const now=Date.now();
    if(now>=Math.min(idle,expiry)) return clearLocalSession();
    if(event?.isTrusted && ["pointerdown","keydown"].includes(event.type)) idle=now+300_000;
    timer=window.setTimeout(check,Math.min(idle,expiry)-now);
  };
  const events=["pointerdown","keydown","pageshow","focus","visibilitychange"];
  events.forEach(name=>window.addEventListener(name,check,true));
  check();
  return ()=>{
    window.clearTimeout(timer);
    events.forEach(name=>window.removeEventListener(name,check,true));
  };
}
