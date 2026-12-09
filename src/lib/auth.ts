import { installed } from './install'
import { UserManager, WebStorageStateStore, type User } from 'oidc-client-ts'
import { runtimeConfig } from './config'

/**
 * Signing in with Keston ID (OpenID Connect, code flow with PKCE). Keston
 * Social is the "social" app in Keston ID; it skips the consent prompt, as one
 * of The Keston Group's own apps.
 *
 * Keston ID's address is KESTON_ID_URL on the server (lib/config.ts), or
 * VITE_ID_URL when the app is built. Without either, it comes from this one's: social.keston.co
 * → id.keston.co, social.keston.localhost → id.keston.localhost.
 */
export function idUrl() {
  const set = (runtimeConfig().idUrl || import.meta.env.VITE_ID_URL)?.replace(/\/+$/, '')
  if (set) return set
  const { protocol, hostname } = window.location
  return `${protocol}//${hostname.replace(/^social\./, 'id.')}`
}

export const userManager = new UserManager({
  authority: idUrl(),
  client_id: 'social',
  redirect_uri: `${window.location.origin}/callback`,
  post_logout_redirect_uri: `${window.location.origin}/`,
  response_type: 'code',
  // offline_access: a refresh token, so the short-lived access token is
  // renewed in the background rather than sending them off to sign in (and
  // losing what they were typing) every 15 minutes. Keston ID can't be
  // framed, so there's no hidden-iframe renewal.
  scope: 'openid profile email offline_access',
  loadUserInfo: false,
  monitorSession: false,
  // The access token lasts 15 minutes. When it runs out, signing in again
  // is a quick redirect: Keston ID still has the browser's session.
  automaticSilentRenew: true,
  // This tab only, in a browser. The installed app (on someone's own phone)
  // keeps it when it's closed, so it opens signed in without a trip to
  // Keston ID (which a slow connection would make long).
  userStore: new WebStorageStateStore({ store: installed.value ? window.localStorage : window.sessionStorage }),
})

/** The signed-in user, if their token is still good (renewed if it's run out). */
export async function currentUser(): Promise<User | null> {
  const user = await userManager.getUser()
  if (user && !user.expired) return user
  return user ? renew() : null
}

let renewing: Promise<User | null> | undefined

/**
 * A fresh access token from the refresh token, without leaving the page;
 * null if that isn't possible (no refresh token, or Keston ID said no, e.g.
 * they signed out elsewhere). One at a time, however many calls ask.
 */
export function renew(): Promise<User | null> {
  renewing ??= (async () => {
    try {
      const user = await userManager.getUser()
      return user?.refresh_token ? await userManager.signinSilent() : null
    } catch {
      return null
    } finally {
      renewing = undefined
    }
  })()
  return renewing
}

// Set on signing out, so the next sign-in starts at Keston ID's account
// chooser. sessionStorage: this tab only, and it outlives the trip to Keston
// ID and back.
const SIGNED_OUT = 'keston-social-signed-out'

/**
 * Splits a login hint into the email and the organisation: "email", or
 * "email|organisation id" when the account is using an organisation it's a
 * guest in (Keston ID's launcher builds them).
 */
export function parseLoginHint(hint: string): { email: string; organisationId?: string } {
  const i = hint.lastIndexOf('|')
  const id = i >= 0 ? hint.slice(i + 1).trim() : ''
  if (/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(id))
    return { email: hint.slice(0, i).trim(), organisationId: id.toLowerCase() }
  return { email: hint.trim() }
}

/** The login hint for the launcher: the account, and the organisation it's using if it's a guest there. */
export function loginHintFor(me: { user: { email: string }; activeOrganisation?: { id: string; kind: string } }): string {
  const org = me.activeOrganisation
  return org?.kind === 'guest' ? `${me.user.email}|${org.id}` : me.user.email
}

/** ?login_hint=email (or email|organisation): the account to sign in as, e.g. from another Keston app's launcher. */
export function loginHint(path = window.location.pathname + window.location.search): string | undefined {
  const hint = new URL(path, window.location.origin).searchParams.get('login_hint')?.trim()
  return hint || undefined
}

/** The path without ?login_hint, so it isn't carried around after signing in. */
export function withoutLoginHint(path: string): string {
  const url = new URL(path, window.location.origin)
  url.searchParams.delete('login_hint')
  return url.pathname + url.search + url.hash
}

/**
 * Off to Keston ID to sign in, coming back to where we were. With a login
 * hint (?login_hint), Keston ID carries on as that account if it's signed in
 * there, without asking which. Just after signing out, it asks: the account
 * chooser, even with one account left.
 */
export function signIn(returnTo = window.location.pathname + window.location.search) {
  const hint = loginHint(returnTo)
  const signedOut = sessionStorage.getItem(SIGNED_OUT) !== null
  sessionStorage.removeItem(SIGNED_OUT)
  return userManager.signinRedirect({
    state: { returnTo: withoutLoginHint(returnTo) },
    ...(signedOut ? { prompt: 'select_account' } : {}),
    ...(hint && !signedOut ? { login_hint: hint } : {}),
  })
}

/**
 * Switch user: Keston ID's account chooser (every account signed in to this
 * browser, and "Use a different account"), then back here as the one picked.
 */
export function switchUser() {
  return userManager.signinRedirect({ prompt: 'select_account', state: { returnTo: '/' } })
}

/**
 * After Keston ID opened a support account (it's now the active account
 * there): sign in again as it, without asking which account.
 */
export async function signInAsActiveAccount(returnTo: string) {
  await userManager.removeUser()
  return userManager.signinRedirect({ prompt: 'none', state: { returnTo } })
}

/**
 * Signs the active account out of Keston ID and its apps. Coming back here
 * goes straight to Keston ID's account chooser (signIn), to pick another
 * account or sign in again.
 */
export function signOut() {
  sessionStorage.setItem(SIGNED_OUT, '1')
  // Unsent drafts (Composer) don't stay behind on a shared computer.
  for (const key of Object.keys(localStorage)) if (key.startsWith('keston-social-draft:')) localStorage.removeItem(key)
  return userManager.signoutRedirect()
}
