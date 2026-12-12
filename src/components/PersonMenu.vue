<script setup lang="ts">
// Right-click (or press and hold) someone's name or picture, like Discord:
// their profile, a message, your nickname for them, their @username.
import { AtSign, Ban, MessageCircle, Pencil, UserRound } from '@lucide/vue'
import { ContextMenu, useNotifications, type ContextMenuItem } from '@thekestongroup/ui'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRouter } from 'vue-router'
import { api } from '../lib/api'
import { displayName, nicknames } from '../lib/nicknames'
import { nameSomeone } from '../lib/people'
import { loadChats, me } from '../lib/session'

const props = defineProps<{
  user: { id: string; name: string; handle?: string; email?: string } | null | undefined
  /** The element it is: an inline name (span) by default. */
  as?: string
}>()
const { t } = useI18n()
const router = useRouter()
const { notify } = useNotifications()

async function message(id: string) {
  try {
    const c = await api.createChat([id])
    await loadChats()
    void router.push(`/messages/${c.id}`)
  } catch (e) {
    notify({ type: 'error', title: t('profile.couldntChat'), description: e instanceof Error ? e.message : String(e) })
  }
}
async function copyHandle(handle: string) {
  try {
    await navigator.clipboard.writeText(`@${handle}`)
    notify({ type: 'success', title: t('people.handleCopied') })
  } catch {
    notify({ type: 'error', title: t('messages.couldntCopy') })
  }
}

async function blockPerson(id: string, name: string) {
  try {
    await api.block(id, true)
    window.dispatchEvent(new CustomEvent('social:blocked', { detail: { id, blocked: true } }))
    notify({ type: 'success', title: t('people.blockedToast', { name }), compact: true })
  } catch (e) {
    notify({ type: 'error', title: t('people.couldntBlock'), description: e instanceof Error ? e.message : String(e) })
  }
}

const items = computed<ContextMenuItem[]>(() => {
  const u = props.user
  if (!u) return []
  const mine = u.id === me.value?.user.id
  const list: ContextMenuItem[] = [{ label: t('people.viewProfile'), icon: UserRound, to: `/directory/${u.id}` }]
  if (!mine) {
    list.push({ label: t('profile.message'), icon: MessageCircle, onSelect: () => void message(u.id) })
    list.push({ label: nicknames.value[u.id] ? t('profile.changeNickname') : t('profile.setNickname'), icon: Pencil, onSelect: () => nameSomeone(u) })
  }
  if (u.handle) list.push({ label: t('people.copyHandle'), icon: AtSign, onSelect: () => void copyHandle(u.handle!) })
  if (!mine) {
    list.push({ label: t('people.block'), icon: Ban, danger: true, onSelect: () => void blockPerson(u.id, displayName(u) ?? u.name) })
  }
  return list
})
</script>

<template>
  <ContextMenu v-if="user" :items="items" :as="as ?? 'span'" :link-component="RouterLink" :title="displayName(user)">
    <slot />
  </ContextMenu>
  <slot v-else />
</template>
