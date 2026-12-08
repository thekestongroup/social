// Sample data for the mockup. Everything here is made up; the real app will
// get people from Keston ID and everything else from its own API.
//
// One app, two kinds of account:
// - personal: public social: feed, Shorts, Watch, messages and servers;
// - work (signed in with an organisation account): a private space for the
//   organisation only: announcements, channels, messages, videos, people.
import { reactive, ref, watch } from 'vue'

export type Account = 'personal' | 'work'
// Kept across reloads so the mockup stays on the account you picked.
export const account = ref<Account>((localStorage.getItem('social-account') as Account | null) ?? 'personal')
watch(account, (a) => localStorage.setItem('social-account', a))

/**
 * What the organisation allows when you're signed in with its account. Set
 * by its admins (in Keston Admin; in the mockup, on the Organisation settings
 * page). Personal accounts have everything.
 */
export const policy = reactive({
  /** Shorts (short vertical video). */
  shorts: false,
  /** Watch: every video, tutorials and guides only (Keston's user guides among them), or only its own. */
  video: 'learning' as 'all' | 'learning' | 'off',
  /** Message and share spaces with people outside the organisation. */
  outside: false,
  /** Posts in the Home feed from the whole organisation, not just announcements. */
  posts: true,
  /** Public posts and photos from outside the organisation (the personal feed). */
  public: false,
  ...JSON.parse(localStorage.getItem('social-policy') ?? '{}'),
})
watch(() => JSON.stringify(policy), (p) => localStorage.setItem('social-policy', p))

export const accounts = {
  personal: { name: 'John Doe', email: 'john@keston.me', label: 'Personal', handle: 'johndoe' },
  work: { name: 'John Doe', email: 'john.doe@example.com', label: 'Example Ltd', handle: 'john' },
}

export interface Person {
  id: string
  name: string
  handle: string
  role?: string
  team?: string
  location?: string
  about: string
  followers?: number
  following?: number
  /** Gradient for their banner and media placeholders. */
  tone: string
}

export interface Comment {
  id: string
  author: string
  body: string
  at: Date
}

export interface Media {
  kind: 'photo' | 'video'
  tone: string
  /** Videos: m:ss. */
  duration?: string
  /** More than one photo. */
  count?: number
}

export interface Post {
  id: string
  account: Account
  author: string
  /** Posted in a space (else to their followers / the whole organisation). */
  space?: string
  body: string
  media?: Media
  at: Date
  likes: number
  liked: boolean
  saved: boolean
  following?: boolean
  pinned?: boolean
  announcement?: { title: string; read: number; ofTotal: number; readByMe: boolean }
  comments: Comment[]
}

export interface Channel {
  id: string
  name: string
  kind: 'text' | 'voice' | 'announcements'
  unread?: number
  /** Voice: who's in it now. */
  inCall?: string[]
}

export interface Space {
  id: string
  account: Account
  name: string
  description: string
  members: number
  joined: boolean
  tone: string
  /** Everyone in the organisation is in it, and only admins post. */
  official?: boolean
  public?: boolean
  channels: Channel[]
}

export interface Message {
  id: string
  author: string
  body: string
  at: Date
  reactions?: { emoji: string; count: number; mine?: boolean }[]
}

export interface Conversation {
  id: string
  account: Account
  with: string[]
  name?: string
  unread?: number
  messages: Message[]
}

export interface Video {
  id: string
  /** Undefined: public, and shown to organisation accounts if their policy allows. */
  account?: Account
  category: 'guide' | 'tutorial' | 'entertainment' | 'company'
  channel: string
  title: string
  description: string
  views: number
  at: Date
  duration: string
  tone: string
  live?: boolean
}

export interface Short {
  id: string
  author: string
  caption: string
  sound: string
  likes: number
  liked: boolean
  comments: number
  tone: string
}

const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000)
const h = 60
const d = 24 * h

// ── People ───────────────────────────────────────────────────────────────────

export const people: Record<string, Person> = {
  me: { id: 'me', name: 'John Doe', handle: 'johndoe', about: 'Weekend runner, weekday spreadsheet person. Manchester.', followers: 412, following: 230, location: 'Manchester', tone: 'from-orange-400 to-rose-600' },
  // Personal
  maya: { id: 'maya', name: 'Maya Chen', handle: 'mayabakes', about: 'Sourdough, sometimes successfully. New recipe every Sunday.', followers: 128_400, following: 310, tone: 'from-amber-300 to-orange-600' },
  leo: { id: 'leo', name: 'Leo Martins', handle: 'leoclimbs', about: 'Climbing, vans and very early starts.', followers: 54_200, following: 812, tone: 'from-emerald-400 to-teal-700' },
  nina: { id: 'nina', name: 'Nina Park', handle: 'ninamakesgames', about: 'Indie game dev. Making a cosy farming game, slowly.', followers: 21_900, following: 402, tone: 'from-violet-400 to-indigo-700' },
  sam: { id: 'sam', name: 'Sam Doe', handle: 'samdoe', about: 'John’s sister. Mostly dog photos.', followers: 190, following: 201, tone: 'from-sky-300 to-blue-600' },
  ollie: { id: 'ollie', name: 'Ollie Grant', handle: 'olliegrant', about: 'Five-a-side on Tuesdays. Don’t ask about the knee.', followers: 340, following: 298, tone: 'from-lime-300 to-green-700' },
  keston: { id: 'keston', name: 'The Keston Group', handle: 'keston', about: 'Guides and tutorials for Keston apps.', followers: 1_900_000, following: 0, tone: 'from-blue-500 to-indigo-800' },
  // Work (Example Ltd)
  priya: { id: 'priya', name: 'Priya Shah', handle: 'priya', role: 'Head of People', team: 'People', location: 'London', about: 'Looking after everyone who works here. My door (and calendar) is open.', tone: 'from-pink-300 to-fuchsia-600' },
  tom: { id: 'tom', name: 'Tom Okafor', handle: 'tom', role: 'Software Engineer', team: 'Engineering', location: 'Remote', about: 'Builds things, breaks fewer of them. Runs the Friday 5k.', tone: 'from-cyan-300 to-sky-700' },
  sara: { id: 'sara', name: 'Sara Lindqvist', handle: 'sara', role: 'Designer', team: 'Product', location: 'London', about: 'Pixels, prototypes and too many houseplants.', tone: 'from-rose-300 to-red-600' },
  mike: { id: 'mike', name: 'Mike Evans', handle: 'mike', role: 'Facilities Lead', team: 'Operations', location: 'Manchester', about: 'If it’s broken, I’ll fix it.', tone: 'from-stone-300 to-stone-600' },
  aisha: { id: 'aisha', name: 'Aisha Rahman', handle: 'aisha', role: 'Account Manager', team: 'Sales', location: 'Leeds', about: 'Talking to customers so you don’t have to.', tone: 'from-yellow-300 to-amber-600' },
}
export const workMe: Person = { ...people.me!, handle: 'john', role: 'Operations Manager', team: 'Operations', about: 'Keeping the lights on. Ask me about rotas or the coffee machine.' }
export const person = (id: string): Person => (id === 'me' && account.value === 'work' ? workMe : people[id] ?? { ...people.me!, id, name: 'Someone' })
export const avatarOf = (id: string) => {
  const p = person(id)
  return { name: p.name, role: p.role ?? `@${p.handle}`, organisation: p.role ? 'Example Ltd' : undefined }
}
export const workPeople = ['priya', 'tom', 'sara', 'mike', 'aisha']

// ── Spaces: servers (personal) and channels (work) ───────────────────────────

export const spaces = reactive<Space[]>([
  {
    id: 'climbing', account: 'personal', name: 'Northern Climbers', description: 'Bouldering, routes and lifts to the Peak.', members: 3_120, joined: true, public: true, tone: 'from-emerald-400 to-teal-700',
    channels: [
      { id: 'general', name: 'general', kind: 'text', unread: 4 },
      { id: 'lifts', name: 'lift-share', kind: 'text' },
      { id: 'beta', name: 'route-beta', kind: 'text' },
      { id: 'lounge', name: 'Lounge', kind: 'voice', inCall: ['leo', 'ollie'] },
    ],
  },
  {
    id: 'cosy', account: 'personal', name: 'Cosy Game Devs', description: 'Making small, kind games together. Devlogs welcome.', members: 18_450, joined: true, public: true, tone: 'from-violet-400 to-indigo-700',
    channels: [
      { id: 'general', name: 'general', kind: 'text' },
      { id: 'devlogs', name: 'devlogs', kind: 'text', unread: 12 },
      { id: 'jam', name: 'Game jam', kind: 'voice', inCall: ['nina'] },
    ],
  },
  {
    id: 'family', account: 'personal', name: 'Doe family', description: 'Just us.', members: 7, joined: true, tone: 'from-sky-300 to-blue-600',
    channels: [{ id: 'general', name: 'general', kind: 'text', unread: 2 }, { id: 'photos', name: 'photos', kind: 'text' }, { id: 'call', name: 'Sunday call', kind: 'voice' }],
  },
  { id: 'bakers', account: 'personal', name: 'Home Bakers', description: 'Bread, cakes and the occasional disaster.', members: 92_300, joined: false, public: true, tone: 'from-amber-300 to-orange-600', channels: [{ id: 'general', name: 'general', kind: 'text' }] },
  { id: 'f1', account: 'personal', name: 'Race Weekend', description: 'Live chat for every Grand Prix.', members: 240_000, joined: false, public: true, tone: 'from-red-400 to-rose-700', channels: [{ id: 'general', name: 'general', kind: 'text' }] },
  // Work
  {
    id: 'everyone', account: 'work', name: 'Example Ltd', description: 'Everyone at Example Ltd. Announcements come from the leadership team.', members: 248, joined: true, official: true, tone: 'from-orange-400 to-rose-600',
    channels: [
      { id: 'announcements', name: 'announcements', kind: 'announcements', unread: 1 },
      { id: 'general', name: 'general', kind: 'text' },
      { id: 'random', name: 'random', kind: 'text', unread: 6 },
      { id: 'townhall', name: 'Town hall', kind: 'voice' },
    ],
  },
  {
    id: 'ops', account: 'work', name: 'Operations', description: 'The operations team.', members: 14, joined: true, tone: 'from-stone-300 to-stone-600',
    channels: [{ id: 'general', name: 'general', kind: 'text', unread: 3 }, { id: 'rotas', name: 'rotas', kind: 'text' }, { id: 'standup', name: 'Stand-up', kind: 'voice', inCall: ['mike'] }],
  },
  {
    id: 'manchester', account: 'work', name: 'Manchester office', description: 'Parking, lunches and building works.', members: 64, joined: true, tone: 'from-cyan-300 to-sky-700',
    channels: [{ id: 'general', name: 'general', kind: 'text' }, { id: 'lunch', name: 'lunch', kind: 'text' }],
  },
  { id: 'running', account: 'work', name: 'Running club', description: 'Friday 5k, race sign-ups and the occasional brag.', members: 31, joined: false, tone: 'from-lime-300 to-green-700', channels: [{ id: 'general', name: 'general', kind: 'text' }] },
  { id: 'wins', account: 'work', name: 'Customer wins', description: 'Good news from customers, big and small.', members: 120, joined: false, tone: 'from-yellow-300 to-amber-600', channels: [{ id: 'general', name: 'general', kind: 'text' }] },
])
export const space = (id: string) => spaces.find((s) => s.id === id)

export const channelMessages = reactive<Record<string, Message[]>>({
  'climbing/general': [
    { id: 'm1', author: 'leo', body: 'Anyone heading to Stanage on Saturday? Forecast looks dry for once.', at: ago(3 * h) },
    { id: 'm2', author: 'ollie', body: 'I’m in if someone can drive. I’ll bring the second pad.', at: ago(2 * h), reactions: [{ emoji: '🙌', count: 3 }] },
    { id: 'm3', author: 'me', body: 'I can take three. Leaving Manchester about 8.', at: ago(90), reactions: [{ emoji: '🚗', count: 2 }, { emoji: '❤️', count: 1 }] },
    { id: 'm4', author: 'leo', body: 'Legend. Put your name on #lift-share so we don’t lose track.', at: ago(80) },
  ],
  'everyone/general': [
    { id: 'w1', author: 'priya', body: 'Reminder: the staff survey closes on Friday. It takes about 5 minutes and it really does change things.', at: ago(5 * h), reactions: [{ emoji: '👍', count: 24 }] },
    { id: 'w2', author: 'tom', body: 'Done ✅ Took 4 minutes.', at: ago(4 * h) },
  ],
  'ops/general': [
    { id: 'o1', author: 'mike', body: 'Car park barrier being replaced Thursday morning. Rope Street car park is free all day with your pass.', at: ago(3 * h) },
    { id: 'o2', author: 'me', body: 'Thanks Mike, I’ll put it in the Monday email too.', at: ago(150), reactions: [{ emoji: '🙏', count: 2, mine: false }] },
    { id: 'o3', author: 'aisha', body: 'Can we get the Leeds rota out by Wednesday? Two customer visits that week.', at: ago(40) },
  ],
})

// ── Messages ─────────────────────────────────────────────────────────────────

export const conversations = reactive<Conversation[]>([
  { id: 'c1', account: 'personal', with: ['sam'], unread: 2, messages: [
    { id: 'd1', author: 'sam', body: 'Are you still coming for Sunday lunch?', at: ago(50) },
    { id: 'd2', author: 'sam', body: 'Mum’s asking if you’re bringing the dog 🐶', at: ago(48) },
  ] },
  { id: 'c2', account: 'personal', with: ['ollie', 'leo'], name: 'Saturday climbing', messages: [
    { id: 'd3', author: 'ollie', body: 'Meet at the café at 9?', at: ago(5 * h) },
    { id: 'd4', author: 'me', body: 'Perfect 👍', at: ago(4 * h) },
  ] },
  { id: 'c3', account: 'personal', with: ['maya'], messages: [{ id: 'd5', author: 'maya', body: 'Thanks for the tip about the oven! It worked.', at: ago(2 * d) }] },
  { id: 'c4', account: 'work', with: ['priya'], unread: 1, messages: [{ id: 'd6', author: 'priya', body: 'Have you got 10 minutes this afternoon to talk about the new starter in Leeds?', at: ago(25) }] },
  { id: 'c5', account: 'work', with: ['tom', 'sara'], name: 'Office move', messages: [
    { id: 'd7', author: 'sara', body: 'Floor plan v3 attached. Desks by the window for the product team?', at: ago(6 * h) },
    { id: 'd8', author: 'tom', body: 'Engineering would like the quiet corner please 😅', at: ago(5 * h) },
  ] },
])

// ── Posts ────────────────────────────────────────────────────────────────────

export const posts = reactive<Post[]>([
  // Personal
  { id: 'p1', account: 'personal', author: 'maya', body: 'Sunday loaf number 52. Finally got the ear I wanted. Recipe in the video 👇', media: { kind: 'photo', tone: 'from-amber-200 to-orange-500', count: 4 }, at: ago(40), likes: 8_204, liked: false, saved: false, following: true, comments: [
    { id: 'k1', author: 'sam', body: 'That looks amazing', at: ago(30) },
  ] },
  { id: 'p2', account: 'personal', author: 'sam', body: 'Someone was very tired after the beach.', media: { kind: 'photo', tone: 'from-sky-200 to-blue-500' }, at: ago(3 * h), likes: 34, liked: true, saved: false, following: true, comments: [] },
  { id: 'p3', account: 'personal', author: 'nina', body: 'Devlog #14: the chickens follow you around now. This took three weeks.', media: { kind: 'video', tone: 'from-violet-300 to-indigo-600', duration: '8:42' }, at: ago(9 * h), likes: 2_190, liked: false, saved: true, comments: [] },
  { id: 'p4', account: 'personal', author: 'leo', space: 'climbing', body: 'Stanage on Saturday, who’s in? Lifts from Manchester and Sheffield.', at: ago(26 * h), likes: 61, liked: false, saved: false, following: true, comments: [] },
  // Work
  { id: 'w1', account: 'work', author: 'priya', space: 'everyone', body: 'From 1 January everyone gets an extra day off on their birthday. Book it in the HR system like any other leave, any time in your birthday month.', at: ago(95), likes: 87, liked: true, saved: false, pinned: true,
    announcement: { title: 'A day off for your birthday', read: 191, ofTotal: 248, readByMe: false },
    comments: [
      { id: 'k2', author: 'tom', body: 'Brilliant, thank you! Does it carry over if my birthday is on a weekend?', at: ago(80) },
      { id: 'k3', author: 'priya', body: 'Yes: take it any working day that month.', at: ago(70) },
    ] },
  { id: 'w2', account: 'work', author: 'aisha', space: 'wins', body: 'Northfield Housing renewed for three more years and added two more sites! Huge thanks to Sara for the redesign they kept mentioning.', at: ago(30 * h), likes: 54, liked: false, saved: false, comments: [] },
  { id: 'w3', account: 'work', author: 'sara', body: 'The new meeting rooms in London are finished. Book them in your calendar as usual.', media: { kind: 'photo', tone: 'from-rose-200 to-red-500', count: 3 }, at: ago(2 * d), likes: 40, liked: false, saved: false, comments: [] },
])

// ── Video ────────────────────────────────────────────────────────────────────

export const videos = reactive<Video[]>([
  { id: 'v1', category: 'tutorial', channel: 'maya', title: 'The only sourdough recipe you need (no fancy kit)', description: 'Everything I’ve learnt in 52 weeks of baking, in one loaf.', views: 412_000, at: ago(2 * d), duration: '18:04', tone: 'from-amber-200 to-orange-500' },
  { id: 'v2', category: 'entertainment', channel: 'nina', title: 'Devlog #14: chickens that follow you', description: 'Pathfinding, feathers and a lot of bugs.', views: 38_100, at: ago(9 * h), duration: '8:42', tone: 'from-violet-300 to-indigo-600' },
  { id: 'v3', category: 'entertainment', channel: 'leo', title: 'Vanlife in the Highlands: 10 days, 9 crags', description: 'Rain, midges, and the best climbing of my life.', views: 96_500, at: ago(6 * d), duration: '24:17', tone: 'from-emerald-300 to-teal-700' },
  { id: 'v4', category: 'entertainment', channel: 'leo', title: 'Live: bouldering Q&A', description: 'Ask me anything.', views: 1_240, at: ago(10), duration: 'LIVE', tone: 'from-lime-300 to-emerald-600', live: true },
  { id: 'v5', category: 'entertainment', channel: 'maya', title: 'Five cakes you can make in a mug', description: 'Two minutes each, I promise.', views: 1_020_000, at: ago(30 * d), duration: '11:30', tone: 'from-pink-200 to-rose-500' },
  { id: 'v6', category: 'tutorial', channel: 'nina', title: 'How I make pixel art trees', description: 'A quick tutorial.', views: 74_800, at: ago(14 * d), duration: '6:55', tone: 'from-green-300 to-emerald-700' },
  // Work
  { id: 'x1', account: 'work', category: 'company', channel: 'priya', title: 'All-hands: November', description: 'Results, the office move and the new birthday leave.', views: 203, at: ago(3 * d), duration: '42:10', tone: 'from-pink-300 to-fuchsia-600' },
  { id: 'x2', account: 'work', category: 'company', channel: 'tom', title: 'How to book leave in the new HR system', description: 'A 3-minute walkthrough.', views: 156, at: ago(12 * d), duration: '3:12', tone: 'from-cyan-300 to-sky-700' },
  { id: 'x3', account: 'work', category: 'company', channel: 'mike', title: 'Fire safety training 2026', description: 'Everyone needs to watch this by 31 December.', views: 188, at: ago(20 * d), duration: '14:00', tone: 'from-orange-300 to-red-600' },
  // Keston's own user guides: long videos every organisation can allow.
  { id: 'g1', category: 'guide', channel: 'keston', title: 'Getting started with Keston Social', description: 'Posts, spaces, messages and video, in one place.', views: 2_400_000, at: ago(40 * d), duration: '16:20', tone: 'from-blue-400 to-indigo-700' },
  { id: 'g2', category: 'guide', channel: 'keston', title: 'Keston Admin: setting up your organisation', description: 'Users, groups, apps and policies, step by step.', views: 310_000, at: ago(21 * d), duration: '27:45', tone: 'from-violet-400 to-purple-700' },
  { id: 'g3', category: 'guide', channel: 'keston', title: 'Keston ID: passkeys and two-step verification', description: 'Sign in without a password.', views: 880_000, at: ago(60 * d), duration: '12:08', tone: 'from-sky-400 to-blue-700' },
])
export const video = (id: string) => videos.find((v) => v.id === id)

export const shorts = reactive<Short[]>([
  { id: 's1', author: 'maya', caption: 'Scoring a loaf, but make it satisfying', sound: 'Original sound · mayabakes', likes: 92_100, liked: false, comments: 1_204, tone: 'from-amber-200 to-orange-600' },
  { id: 's2', author: 'leo', caption: 'Took me 40 goes. Worth it.', sound: 'Upbeat acoustic', likes: 31_800, liked: true, comments: 412, tone: 'from-emerald-300 to-teal-700' },
  { id: 's3', author: 'nina', caption: 'Chicken physics: before and after', sound: 'Original sound · ninamakesgames', likes: 12_400, liked: false, comments: 233, tone: 'from-violet-300 to-indigo-700' },
])

// ── Helpers ──────────────────────────────────────────────────────────────────

/** The videos you can see: everything (personal), or what the organisation allows. */
export function visibleVideos(): Video[] {
  if (account.value === 'personal') return videos.filter((v) => v.account !== 'work')
  if (policy.video === 'off') return videos.filter((v) => v.account === 'work')
  return videos.filter((v) => v.account === 'work' || (v.account === undefined && (policy.video === 'all' || v.category === 'guide' || v.category === 'tutorial')))
}

const compact = new Intl.NumberFormat('en-GB', { notation: 'compact', maximumFractionDigits: 1 })
export const count = (n: number) => compact.format(n)
