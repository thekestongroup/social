import { currentUser, renew, signIn } from './auth'
import { t, te } from '../i18n'

/**
 * Keston Social's API (the Go server in api/, at /api). Every call carries
 * the signed-in person's Keston ID token; without one (or when it's run out)
 * it's off to Keston ID to sign in again.
 */

export interface User {
  id: string
  organisationId: string
  name: string
  /** Their username in every Keston app (@handle), if Keston Social knows it. */
  handle?: string
  email?: string
  picture?: string
  organisation?: string
  personal: boolean
}

/** Who may @mention a personal account (Settings → Privacy). Friends: people who follow each other. */
export type MentionPrivacy = 'no_one' | 'friends' | 'friends_of_friends' | 'everyone'

/** Who sees a personal account's online status and last seen (Settings → Privacy). */
export type LastSeenPrivacy = 'no_one' | 'friends' | 'everyone'

export interface Privacy {
  mentions: MentionPrivacy
  lastSeen: LastSeenPrivacy
  readReceipts: boolean
  /** A personal account: these are theirs to choose (otherwise their organisation's). */
  personal: boolean
}

/** Someone's online status, if they share it with you. */
export interface Presence {
  userId: string
  status: 'online' | 'away' | 'offline'
  /** When offline: when they were last on Keston Social. */
  lastSeen?: string
}

/** Up to when someone's read a chat (if you can both see read receipts). */
export interface Read {
  userId: string
  readAt: string
}

export interface Organisation {
  id: string
  name: string
  personal: boolean
}

export interface Preferences {
  /** Voice messages one after another play on by themselves. */
  autoContinueVoice: boolean
  /** Double-tapping a message reacts with this. */
  doubleTapReaction: string
}

export interface Me {
  user: User
  organisation: Organisation
  /** They said "No, don't ask me again" to turning notifications on. */
  noNotificationPrompt?: boolean
  /** Their own choices for how the app works. */
  preferences?: Preferences
  /**
   * What they can do, from their organisation's settings (Keston Admin →
   * Apps → Keston Social). editWindow: seconds after sending that a message
   * can be edited; 0 is any time.
   */
  can: {
    outside: boolean
    public: boolean
    edit: boolean
    editWindow: number
    gifs: boolean
    /** Their organisation limits reactions to these emoji; null is any. */
    reactions: string[] | null
  }
  /** GIF search: the app calls Giphy itself, with this key and rating. */
  giphy: { key: string; rating: string } | null
}

export type AttachmentKind = 'image' | 'voice' | 'video' | 'gif'

export interface Attachment {
  kind: AttachmentKind
  mediaId?: string
  contentType?: string
  duration?: number
  /** A voice message's loudness, levels from 0 to 1, for its waveform (made by the server). */
  waveform?: number[]
  /** The file (a signed link), or the GIF. */
  url?: string
  preview?: string
  width?: number
  height?: number
  title?: string
  /** A processed video: its HLS stream (sizes for every connection). */
  stream?: string
  /** A processed video's poster picture. */
  poster?: string
  /** A ThumbHash of the picture (or video poster): a very blurry version shows while it loads. */
  placeholder?: string
  /** The video is still being processed: it plays as uploaded meanwhile. */
  processing?: boolean
}

/** An upload sent in parts (videos): see lib/upload. */
export interface Upload {
  id: string
  partSize: number
  parts: number
  received: number[]
}

export interface Message {
  id: string
  chatId?: string
  channelId?: string
  author: User | null
  body: string
  attachments: Attachment[]
  createdAt: string
  editedAt?: string
  deleted?: boolean
  /** Who it @mentions. */
  mentions?: User[]
  /** Emoji reactions, as the viewer sees them. */
  reactions?: Reaction[]
  /** Voice messages: how much people have heard (yours, and others' where read receipts allow). */
  listens?: Listen[]
  /** The message it replies to, as a quote. */
  replyTo?: { id: string; authorId?: string; authorName?: string; body: string; attachments?: boolean; deleted?: boolean }
}

/** Something on the bell: new messages in a chat, a mention, a reply, a reaction to your message. */
export interface SocialNotification {
  id: string
  /** live: your video or Short has finished processing (data.attachment: video or short; data.text: its title). */
  kind: 'message' | 'mention' | 'reply' | 'reaction' | 'live'
  tag: string
  /** What your devices were sent: who, where, the text, the emoji, where it goes. */
  data: { from: string; where?: string; text?: string; attachment?: string; emoji?: string; url: string; icon?: string }
  /** New messages: how many since you last looked. */
  count: number
  createdAt: string
  editedAt?: string
  readAt?: string
}

/** How much of a voice message someone has heard: [start, end] parts in seconds. */
export interface Listen {
  mediaId: string
  userId: string
  ranges: Array<[number, number]>
  position: number
  updatedAt: string
}

export type ChatMember = User & { role?: 'admin' | 'member' }

export interface Chat {
  id: string
  name: string
  icon?: string
  isGroup: boolean
  myRole?: 'admin' | 'member'
  activeAt: string
  members: ChatMember[]
  unread: number
  last?: Message
  /** Up to when the others have read it (those whose read receipts you can see). */
  reads?: Read[]
  /** You closed it and nothing's been said since: under Closed chats. */
  closed?: boolean
  /** Muted (no notifications) until then. */
  mutedUntil?: string
  /** Muted until it's unmuted. */
  mutedForever?: boolean
}

export interface Channel {
  id: string
  serverId: string
  name: string
  position: number
}

export type ServerNotify = 'all' | 'mentions' | 'none'

export interface Server {
  id: string
  organisationId: string
  name: string
  description: string
  /** Listed for everyone in the organisation. */
  open: boolean
  /** Joining needs an owner or admin's approval. */
  approval: boolean
  members: number
  role: '' | 'owner' | 'admin' | 'member'
  /** They've asked to join and are waiting. */
  requested: boolean
  /** What you're told about (if you're in it): every message, only @mentions, or nothing. */
  notify?: ServerNotify
  /** For owners and admins: how many are waiting. */
  requests?: number
  channels?: Channel[]
  createdAt: string
  editedAt?: string
}

export interface ServerInvite {
  code: string
  serverId: string
  createdBy?: string
  maxUses: number
  uses: number
  expiresAt?: string
  createdAt: string
}

export interface InvitePreview {
  code: string
  server: Server
  expiresAt?: string
  maxUses: number
  uses: number
}

export type PostKind = 'post' | 'video' | 'short'

export interface Post {
  id: string
  author: User
  kind: PostKind
  title?: string
  body: string
  attachments: Attachment[]
  public: boolean
  replyTo?: string
  /** Whose post it replies to, if they may see it ("Replying to @ben"). */
  replyingTo?: { id: string; name: string; handle?: string }
  createdAt: string
  editedAt?: string
  likes: number
  liked: boolean
  replies: number
  reposts: number
  /** You've reposted it. */
  reposted: boolean
  /** You've bookmarked it. */
  bookmarked?: boolean
  /** You (first) and people you follow who reposted it, most recent first. */
  repostedBy?: { id: string; name: string; handle?: string }[]
  /** When it reached your feed (its time, or when it was reposted). */
  feedAt?: string
  /** Who it @mentions. */
  mentions?: User[]
  /** Emoji reactions, as the viewer sees them. */
  reactions?: Reaction[]
}

export interface LinkPreview {
  url: string
  title?: string
  description?: string
  imageUrl?: string
  siteName?: string
}

export interface Gif {
  url: string
  preview: string
  width: number
  height: number
  title: string
}

export interface Person {
  user: User
  /** likes: on all their posts, videos and shorts. */
  follows: { followers: number; following: number; followed: boolean; likes: number }
  canMessage: boolean
  blocked?: boolean
}

export interface LauncherApp {
  id: string
  label: string
  href: string
  icon?: string
  logoUrl?: string
  /** Signs in with Keston ID, so the launcher adds the login hint. */
  signsIn?: boolean
}

/** An emoji on a message or post: how many, and whether one's yours. */
export interface Reaction {
  emoji: string
  count: number
  mine: boolean
}

export class ApiError extends Error {
  status: number
  code: string
  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

/** The signed-in person's token, or off to sign in. */
export async function token(): Promise<string> {
  const user = await currentUser()
  if (!user) {
    await signIn()
    throw new ApiError(401, 'signed_out', t('errors.signingIn'))
  }
  return user.access_token
}

async function call<T>(method: string, path: string, body?: unknown, init: RequestInit = {}): Promise<T> {
  const send = async (bearer: string) => {
    const headers: Record<string, string> = { Authorization: `Bearer ${bearer}`, Accept: 'application/json' }
    if (body !== undefined && !(body instanceof Blob)) headers['Content-Type'] = 'application/json'
    return fetch(`/api${path}`, {
      method,
      headers: { ...headers, ...(init.headers as Record<string, string> | undefined) },
      body: body === undefined ? undefined : body instanceof Blob ? body : JSON.stringify(body),
      signal: init.signal,
    })
  }
  let res = await send(await token())
  // The token ran out on the way: renew it quietly and try once more.
  if (res.status === 401) {
    const fresh = await renew()
    if (fresh) res = await send(fresh.access_token)
  }
  if (res.status === 401) {
    await signIn()
    throw new ApiError(401, 'signed_out', t('errors.signingIn'))
  }
  if (!res.ok) {
    let code = 'error'
    let message = t('errors.generic')
    try {
      const e = await res.json()
      code = e.code ?? e.error ?? code
      // The server's words, in the person's language: errors.<key>.
      message = e.key && te(`errors.${e.key}`) ? t(`errors.${e.key}`, e.values ?? {}) : (e.message ?? message)
    } catch {
      // Not JSON: keep the general message.
    }
    throw new ApiError(res.status, code, message)
  }
  if (res.status === 204) return undefined as T
  return res.json() as Promise<T>
}

/** How long a part may go without any bytes getting through before it's
 * given up on (and tried again): a phone that lost signal, or a request
 * that hung, rather than staying stuck for ever. */
const STALLED_MS = 30_000

/**
 * One part of an upload, reporting how much of it has gone as it goes (so
 * the progress bar moves within a part on a slow connection). XHR, not
 * fetch: fetch can't tell how much of a request has been sent.
 */
async function sendPart(url: string, part: Blob, progress?: (loaded: number) => void, signal?: AbortSignal): Promise<void> {
  const once = (bearer: string) =>
    new Promise<number>((resolve, reject) => {
      const xhr = new XMLHttpRequest()
      let stall: ReturnType<typeof setTimeout> | undefined
      let stalled = false
      const restart = () => {
        clearTimeout(stall)
        stall = setTimeout(() => ((stalled = true), xhr.abort()), STALLED_MS)
      }
      const done = () => {
        clearTimeout(stall)
        signal?.removeEventListener('abort', abort)
      }
      const abort = () => xhr.abort()
      xhr.open('PUT', url)
      xhr.setRequestHeader('Authorization', `Bearer ${bearer}`)
      xhr.setRequestHeader('Content-Type', 'application/octet-stream')
      xhr.upload.onprogress = (e) => {
        restart()
        progress?.(e.loaded)
      }
      xhr.onload = () => (done(), resolve(xhr.status))
      // Network trouble or a stall: worth trying again (a 5xx-like failure).
      xhr.onerror = () => (done(), reject(new ApiError(503, 'network', t('errors.generic'))))
      xhr.onabort = () => {
        done()
        reject(stalled ? new ApiError(408, 'stalled', t('errors.generic')) : (signal?.reason ?? new DOMException('Aborted', 'AbortError')))
      }
      signal?.addEventListener('abort', abort)
      restart()
      xhr.send(part)
    })
  let status = await once(await token())
  if (status === 401) {
    const fresh = await renew()
    if (fresh) status = await once(fresh.access_token)
  }
  if (status === 401) {
    await signIn()
    throw new ApiError(401, 'signed_out', t('errors.signingIn'))
  }
  if (status < 200 || status >= 300) throw new ApiError(status, 'error', t('errors.generic'))
  progress?.(part.size)
}

const q = (params: Record<string, string | number | boolean | undefined>) => {
  const s = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== '' && v !== false) s.set(k, String(v))
  const str = s.toString()
  return str ? `?${str}` : ''
}

export const api = {
  me: () => call<Me>('GET', '/me'),
  launcher: () => call<LauncherApp[]>('GET', '/launcher'),

  people: (query = '', opts: { mentionable?: boolean } = {}) => call<User[]>('GET', `/people${q({ q: query, mentionable: opts.mentionable ? 1 : undefined })}`),
  person: (id: string) => call<Person>('GET', `/people/${id}`),
  follow: (id: string, on: boolean) => call<Person['follows']>('PUT', `/people/${id}/follow`, { on }),
  blocks: () => call<User[]>('GET', '/blocks'),
  block: (id: string, on: boolean) => call<{ blocked: boolean }>('PUT', `/people/${id}/block`, { on }),
  privacy: () => call<Privacy>('GET', '/me/privacy'),
  setPreferences: (change: Partial<Preferences>) => call<Preferences>('PUT', '/me/preferences', change),
  setPrivacy: (change: Partial<Omit<Privacy, 'personal'>>) => call<Privacy>('PUT', '/me/privacy', change),
  /** ask: false is "No, don't ask me again" to turning notifications on, on every device. */
  setNotificationPrompt: (ask: boolean) => call<void>('PUT', '/me/notification-prompt', { ask }),
  presence: (ids: string[]) => call<Presence[]>('GET', `/presence${q({ ids: ids.join(',') })}`),
  /** This device is in use (every 25 seconds while it is). */
  inUse: () => call<void>('POST', '/me/presence', { away: false }),
  pushKey: () => call<{ publicKey: string }>('GET', '/push'),
  subscribePush: (subscription: PushSubscriptionJSON) => call<void>('POST', '/push/subscriptions', subscription),
  unsubscribePush: (endpoint: string) => call<void>('DELETE', '/push/subscriptions', { endpoint }),
  nicknames: () => call<{ userId: string; nickname: string }[]>('GET', '/nicknames'),
  setNickname: (id: string, nickname: string) => call<{ userId: string; nickname: string }>('PUT', `/nicknames/${id}`, { nickname }),

  chats: () => call<Chat[]>('GET', '/chats'),
  createChat: (userIds: string[], name = '') => call<Chat>('POST', '/chats', { userIds, name }),
  chat: (id: string) => call<Chat>('GET', `/chats/${id}`),
  renameChat: (id: string, name: string) => call<Chat>('PATCH', `/chats/${id}`, { name }),
  updateChat: (id: string, body: { name?: string; iconMediaId?: string }) => call<Chat>('PATCH', `/chats/${id}`, body),
  addToChat: (id: string, userIds: string[]) => call<Chat>('POST', `/chats/${id}/members`, { userIds }),
  removeChatMember: (id: string, userId: string) => call<Chat>('DELETE', `/chats/${id}/members/${userId}`),
  setChatRole: (id: string, userId: string, role: 'admin' | 'member') => call<Chat>('PUT', `/chats/${id}/members/${userId}`, { role }),
  leaveChat: (id: string) => call<void>('DELETE', `/chats/${id}/members/me`),
  chatMessages: (id: string, before?: string) => call<Message[]>('GET', `/chats/${id}/messages${q({ before })}`),
  sendToChat: (id: string, body: string, attachments: Attachment[], replyTo?: string) => call<Message>('POST', `/chats/${id}/messages`, { body, attachments, replyTo }),
  notifications: () => call<SocialNotification[]>('GET', '/notifications'),
  setServerNotify: (id: string, notify: ServerNotify) => call<void>('PUT', `/servers/${id}/notifications`, { notify }),
  readChannel: (id: string) => call<void>('POST', `/channels/${id}/read`),
  readNotifications: () => call<void>('POST', '/notifications/read'),
  clearNotifications: () => call<void>('DELETE', '/notifications'),
  readChat: (id: string) => call<void>('POST', `/chats/${id}/read`),
  closeChat: (id: string, closed: boolean) => call<void>(closed ? 'POST' : 'DELETE', `/chats/${id}/close`),
  /** minutes < 0: until it's unmuted; 0: unmute. */
  muteChat: (id: string, minutes: number) => (minutes ? call<void>('PUT', `/chats/${id}/mute`, { minutes }) : call<void>('DELETE', `/chats/${id}/mute`)),
  chatTyping: (id: string) => call<void>('POST', `/chats/${id}/typing`),
  channelTyping: (id: string) => call<void>('POST', `/channels/${id}/typing`),

  servers: () => call<Server[]>('GET', '/servers'),
  discoverServers: (query = '') => call<Server[]>('GET', `/servers/discover${q({ q: query })}`),
  createServer: (body: { name: string; description: string; open: boolean; approval: boolean }) => call<Server>('POST', '/servers', body),
  server: (id: string) => call<Server>('GET', `/servers/${id}`),
  updateServer: (id: string, body: { name: string; description: string; open: boolean; approval: boolean }) => call<Server>('PATCH', `/servers/${id}`, body),
  deleteServer: (id: string) => call<void>('DELETE', `/servers/${id}`),
  joinServer: (id: string) => call<Server>('POST', `/servers/${id}/join`),
  reactToMessage: (id: string, emoji: string, on: boolean) =>
    call<Reaction[]>(on ? 'PUT' : 'DELETE', `/messages/${id}/reactions/${encodeURIComponent(emoji)}`),
  /** Save what you've heard of a voice message, and tell the others where you are. */
  listen: (id: string, mediaId: string, body: { ranges: Array<[number, number]>; position: number; playing: boolean; rate: number }) =>
    call<{ ranges: Array<[number, number]> }>('PUT', `/messages/${id}/listens/${mediaId}`, body),
  /** The emoji they react with most, most first. */
  favouriteReactions: () => call<string[]>('GET', '/me/reactions'),
  reactToPost: (id: string, emoji: string, on: boolean) =>
    call<Reaction[]>(on ? 'PUT' : 'DELETE', `/posts/${id}/reactions/${encodeURIComponent(emoji)}`),
  leaveServer: (id: string) => call<void>('POST', `/servers/${id}/leave`),
  withdrawJoinRequest: (id: string) => call<Server>('DELETE', `/servers/${id}/join`),
  joinRequests: (id: string) => call<User[]>('GET', `/servers/${id}/requests`),
  answerJoinRequest: (id: string, user: string, approve: boolean) => call<void>('POST', `/servers/${id}/requests/${user}`, { approve }),
  serverMembers: (id: string) => call<(User & { role: Server['role'] })[]>('GET', `/servers/${id}/members`),
  addToServer: (id: string, userIds: string[]) => call<void>('POST', `/servers/${id}/members`, { userIds }),
  setServerRole: (id: string, userId: string, role: 'admin' | 'member') => call<void>('PUT', `/servers/${id}/members/${userId}`, { role }),
  removeFromServer: (id: string, userId: string) => call<void>('DELETE', `/servers/${id}/members/${userId}`),
  serverInvites: (id: string) => call<ServerInvite[]>('GET', `/servers/${id}/invites`),
  createServerInvite: (id: string, body: { maxUses?: number; expiresInHours?: number } = {}) =>
    call<ServerInvite>('POST', `/servers/${id}/invites`, body),
  revokeServerInvite: (id: string, code: string) => call<void>('DELETE', `/servers/${id}/invites/${code}`),
  invitePreview: (code: string) => call<InvitePreview>('GET', `/invites/${encodeURIComponent(code)}`),
  joinByInvite: (code: string) => call<Server>('POST', `/invites/${encodeURIComponent(code)}/join`),
  createChannel: (serverId: string, name: string) => call<Channel>('POST', `/servers/${serverId}/channels`, { name }),
  renameChannel: (id: string, name: string) => call<void>('PATCH', `/channels/${id}`, { name }),
  deleteChannel: (id: string) => call<void>('DELETE', `/channels/${id}`),
  channelMessages: (id: string, before?: string) => call<Message[]>('GET', `/channels/${id}/messages${q({ before })}`),
  sendToChannel: (id: string, body: string, attachments: Attachment[], replyTo?: string) => call<Message>('POST', `/channels/${id}/messages`, { body, attachments, replyTo }),

  message: (id: string) => call<Message>('GET', `/messages/${id}`),
  editMessage: (id: string, body: string) => call<Message>('PATCH', `/messages/${id}`, { body }),
  deleteMessage: (id: string) => call<void>('DELETE', `/messages/${id}`),

  posts: (params: { kind?: PostKind; following?: boolean; author?: string; tag?: string; before?: string }) => call<Post[]>('GET', `/posts${q(params)}`),
  bookmarks: (before?: string) => call<Post[]>('GET', `/bookmarks${q({ before })}`),
  createPost: (body: { kind: PostKind; title?: string; body: string; attachments: Attachment[]; public?: boolean; replyTo?: string }) =>
    call<Post>('POST', '/posts', body),
  post: (id: string) => call<{ post: Post; replies: Post[] }>('GET', `/posts/${id}`),
  editPost: (id: string, body: string, title?: string) => call<Post>('PATCH', `/posts/${id}`, title === undefined ? { body } : { title, body }),
  deletePost: (id: string) => call<void>('DELETE', `/posts/${id}`),
  repost: (id: string, on: boolean) =>
    call<{ reposts: number; reposted: boolean; repostedBy: Post['repostedBy'] }>('PUT', `/posts/${id}/repost`, { on }),
  like: (id: string, on: boolean) => call<{ likes: number; liked: boolean }>('PUT', `/posts/${id}/like`, { on }),
  bookmark: (id: string, on: boolean) => call<{ bookmarked: boolean }>('PUT', `/posts/${id}/bookmark`, { on }),

  gifFavourites: () => call<Gif[]>('GET', '/gifs/favourites'),
  favouriteGif: (gif: Gif, on: boolean) => call<void>('PUT', '/gifs/favourites', { gif, on }),
  linkPreview: (url: string) => call<LinkPreview | undefined>('GET', `/link-preview${q({ url })}`),

  /** Uploads a file: a picture, a voice message or a video. */
  startUpload: (info: { kind: 'video'; contentType: string; size: number; duration?: number; width?: number; height?: number }) =>
    call<Upload>('POST', '/uploads', info),
  uploadStatus: (id: string) => call<Upload>('GET', `/uploads/${id}`),
  uploadPart: (id: string, n: number, part: Blob, progress?: (loaded: number) => void, signal?: AbortSignal) =>
    sendPart(`/api/uploads/${id}/parts/${n}`, part, progress, signal),
  completeUpload: (id: string) => call<Attachment & { id: string }>('POST', `/uploads/${id}/complete`),
  /** `trim`: a voice message's part to keep, [from, to] in seconds (the server cuts it). */
  upload: (kind: 'image' | 'voice' | 'video', file: Blob, info: { duration?: number; width?: number; height?: number; trim?: [number, number] } = {}) =>
    call<Attachment & { id: string }>(
      'POST',
      `/media${q({ kind, duration: info.duration ? info.duration.toFixed(1) : undefined, width: info.width ? String(info.width) : undefined, height: info.height ? String(info.height) : undefined, from: info.trim ? info.trim[0].toFixed(2) : undefined, to: info.trim ? info.trim[1].toFixed(2) : undefined })}`,
      file,
      {
        headers: { 'Content-Type': file.type.split(';')[0] || 'application/octet-stream' },
      },
    ),
}

/** The newest messages come first from the API: oldest first for showing. */
export const oldestFirst = <T extends { createdAt: string }>(list: T[]) =>
  [...list].sort((a, b) => a.createdAt.localeCompare(b.createdAt))
