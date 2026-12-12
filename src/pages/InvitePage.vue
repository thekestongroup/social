<script setup lang="ts">
// Join a server from a shareable invite link (/invites/:code).
import { Users } from '@lucide/vue'
import { AsyncState, Button, Card, EmptyState, EmojiText, useNotifications } from '@thekestongroup/ui'
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRouter } from 'vue-router'
import { api, type InvitePreview } from '../lib/api'
import { loadServers } from '../lib/session'

const { t } = useI18n()
const props = defineProps<{ code: string }>()
const router = useRouter()
const { notify } = useNotifications()

const preview = ref<InvitePreview>()
const loading = ref(true)
const error = ref<string | null>(null)
const joining = ref(false)

async function load() {
  loading.value = true
  error.value = null
  try {
    preview.value = await api.invitePreview(props.code)
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}
onMounted(load)

async function join() {
  if (!preview.value || joining.value) return
  if (preview.value.server.role) {
    void router.push(`/servers/${preview.value.server.id}`)
    return
  }
  joining.value = true
  try {
    const server = await api.joinByInvite(props.code)
    await loadServers()
    void router.push(`/servers/${server.id}`)
  } catch (e) {
    notify({ type: 'error', title: t('servers.couldntJoin'), description: e instanceof Error ? e.message : String(e) })
  } finally {
    joining.value = false
  }
}
</script>

<template>
  <div class="mx-auto flex w-full max-w-md flex-1 items-center justify-center p-4 sm:p-6">
    <AsyncState :loading="loading" :error="error" retryable class="w-full" @retry="load">
      <Card v-if="preview" padding="md" class="w-full">
        <EmptyState
          :icon="Users"
          :title="preview.server.name"
          :description="preview.server.description || t('invite.description')"
        >
          <p class="mb-4 text-xs text-ink/65">
            <EmojiText :text="t('servers.members', preview.server.members)" :jumbo="false" />
          </p>
          <div class="flex flex-wrap justify-center gap-2">
            <Button variant="primary" :disabled="joining" @click="join">
              {{ preview.server.role ? t('invite.open') : t('invite.join') }}
            </Button>
            <Button variant="basic" :as="RouterLink" to="/servers">{{ t('notFound.goHome') }}</Button>
          </div>
        </EmptyState>
      </Card>
    </AsyncState>
  </div>
</template>
