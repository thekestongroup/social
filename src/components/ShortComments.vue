<script setup lang="ts">
// A Short's comments: on a phone in a drawer over it (like TikTok), on a
// computer in a card beside it (panel, like YouTube Shorts). The replies,
// and a box to add yours at the bottom.
import { MessageCircle, X } from '@lucide/vue'
import { AsyncState, Button, Card, Drawer } from '@thekestongroup/ui'
import { h, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Attachment, type Post } from '../lib/api'
import Composer from './Composer.vue'
import PostCard from './PostCard.vue'

const { t } = useI18n()
const props = defineProps<{ short?: Post; panel?: boolean }>()
const open = defineModel<boolean>('open', { default: false })
const replies = ref<Post[]>([])
const loading = ref(false)
const error = ref<string | null>(null)

async function load() {
  if (!props.short) return
  loading.value = true
  error.value = null
  try {
    replies.value = (await api.post(props.short.id)).replies
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}
watch([open, () => props.short?.id], ([o]) => o && void load(), { immediate: true })

async function reply(body: string, attachments: Attachment[]) {
  if (!props.short) return
  const p = await api.createPost({ kind: 'post', body, attachments, replyTo: props.short.id })
  replies.value.push(p)
  props.short.replies++
}

// The list and the box, in either.
const body = () => [
  h('div', { class: 'flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto pb-3' }, [
    h(
      AsyncState,
      { loading: loading.value, error: error.value, empty: !replies.value.length, emptyTitle: t('posts.firstComment'), emptyIcon: MessageCircle, retryable: true, onRetry: load },
      () =>
        replies.value.map((r) =>
          h(PostCard, {
            key: r.id,
            post: r,
            inThread: true,
            onDeleted: (id: string) => {
              replies.value = replies.value.filter((x) => x.id !== id)
              if (props.short) props.short.replies--
            },
          }),
        ),
    ),
  ]),
  props.short
    ? h('div', { class: 'border-t border-ink/15 pt-3' }, [
        h(Composer, {
          key: props.short.id,
          draftKey: `reply:${props.short.id}`,
          label: t('posts.yourReply'),
          placeholder: t('posts.replyPlaceholder'),
          submitLabel: t('posts.reply'),
          maxLength: 2000,
          allow: ['image', 'gif'],
          send: reply,
        }),
      ])
    : null,
]
</script>

<template>
  <Card v-if="panel && open" padding="none" class="flex min-h-0 flex-col" :aria-label="t('posts.replies', short?.replies ?? 0)">
    <header class="flex items-center justify-between gap-2 border-b border-ink/15 py-2 pr-2 pl-4">
      <h2 class="text-lg font-bold">{{ t('posts.replies', short?.replies ?? 0) }}</h2>
      <Button variant="ghost" size="sm" square :aria-label="t('common.close')" @click="open = false"><X aria-hidden="true" /></Button>
    </header>
    <div class="flex min-h-0 flex-1 flex-col p-4">
      <component :is="body" />
    </div>
  </Card>
  <Drawer v-else-if="!panel" v-model:open="open" :title="t('posts.comments')" height="75dvh">
    <div class="flex min-h-0 flex-1 flex-col">
      <component :is="body" />
    </div>
  </Drawer>
</template>
