<script setup lang="ts">
// Post a video or a Short: pick the file (it uploads straight away), then a
// title and a description.
import { videoInfo } from '../lib/videoInfo'
import { Upload } from '@lucide/vue'
import { Button, Input, InputTextArea, Progress, Slideover, Switch, useNotifications } from '@thekestongroup/ui'
import { computed, ref } from 'vue'
import { api, type Post } from '../lib/api'
import { uploadVideo } from '../lib/upload'
import { me } from '../lib/session'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const open = defineModel<boolean>('open', { default: false })
const props = defineProps<{ kind: 'video' | 'short' }>()
const emit = defineEmits<{ posted: [post: Post] }>()
const { notify } = useNotifications()

const title = ref('')
const body = ref('')
const everyone = ref(false)
const file = ref<File>()
const mediaId = ref<string>()
const duration = ref<number>()
const uploading = ref(false)
const sent = ref(0)
const total = ref(0)
let stop: AbortController | undefined
const uploadError = ref('')
const posting = ref<'idle' | 'loading'>('idle')
const input = ref<HTMLInputElement>()
const preview = ref<string>()

const canChoose = computed(() => !!me.value && !me.value.organisation.personal && me.value.can.public)
const ready = computed(() => !!mediaId.value && (props.kind === 'short' || !!title.value.trim()))


async function picked(e: Event) {
  const f = (e.target as HTMLInputElement).files?.[0]
  if (!f) return
  file.value = f
  mediaId.value = undefined
  uploadError.value = ''
  if (preview.value) URL.revokeObjectURL(preview.value)
  preview.value = URL.createObjectURL(f)
  const info = await videoInfo(f)
  duration.value = info.duration
  if (props.kind === 'short' && duration.value && duration.value > 90) {
    uploadError.value = t('upload.shortTooLong')
    return
  }
  stop?.abort()
  const mine = (stop = new AbortController())
  uploading.value = true
  sent.value = 0
  total.value = f.size
  try {
    const up = await uploadVideo(f, info, (s, n) => ((sent.value = s), (total.value = n)), mine.signal)
    if (mine === stop) mediaId.value = up.id
  } catch (err) {
    if (mine === stop) uploadError.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (mine === stop) uploading.value = false
  }
}

const percent = computed(() => (total.value ? Math.floor((sent.value / total.value) * 100) : 0))

function reset() {
  stop?.abort()
  stop = undefined
  uploading.value = false
  title.value = body.value = ''
  file.value = mediaId.value = duration.value = undefined
  if (preview.value) URL.revokeObjectURL(preview.value)
  preview.value = undefined
  uploadError.value = ''
}

async function post() {
  if (!mediaId.value) return
  posting.value = 'loading'
  try {
    const p = await api.createPost({
      kind: props.kind,
      title: title.value.trim(),
      body: body.value.trim(),
      attachments: [{ kind: 'video', mediaId: mediaId.value }],
      public: everyone.value,
    })
    emit('posted', p)
    notify({ type: 'success', title: props.kind === 'short' ? t('upload.shortPosted') : t('upload.videoPosted'), compact: true })
    reset()
    open.value = false
  } catch (e) {
    notify({ type: 'error', title: t('upload.couldntPost'), description: e instanceof Error ? e.message : String(e) })
  } finally {
    posting.value = 'idle'
  }
}
</script>

<template>
  <Slideover
    v-model:open="open"
    :title="kind === 'short' ? t('shorts.post') : t('videos.post')"
    :description="kind === 'short' ? t('upload.shortDescription') : t('upload.videoDescription')"
    :unsaved-changes="!!file"
    @discard="reset"
  >
    <template #body>
      <form id="upload-video" class="flex flex-col gap-4" @submit.prevent="post">
        <input ref="input" type="file" accept="video/mp4,video/webm,video/quicktime" class="hidden" @change="picked" />
        <video v-if="preview" :src="preview" controls playsinline :class="['w-full rounded-lg bg-black', kind === 'short' ? 'mx-auto aspect-9/16 max-h-96 w-auto' : 'aspect-video']" />
        <Button type="button" @click="input?.click()">
          <Upload class="size-4" aria-hidden="true" /> {{ file ? t('upload.chooseDifferent') : t('upload.choose') }}
        </Button>
        <div v-if="uploading" class="flex flex-col gap-1">
          <Progress :value="percent" :max="100" :label="t('upload.uploading')" />
          <p class="text-sm text-ink/65" aria-live="polite">{{ t('upload.progress', { percent }) }}</p>
        </div>
        <p v-else-if="mediaId" class="text-sm text-ink/65">{{ t('upload.processingNote') }}</p>
        <p v-if="uploadError" class="text-sm text-red-fg" role="alert">{{ uploadError }}</p>
        <Input v-if="kind === 'video'" v-model="title" :label="t('upload.title')" :max-length="150" />
        <InputTextArea v-model="body" :label="kind === 'video' ? t('upload.description') : t('upload.caption')" :max-length="2000" />
        <Switch v-if="canChoose" v-model="everyone" :label="t('home.public')" :description="t('upload.publicDescription')" />
      </form>
    </template>
    <template #footer>
      <Button type="submit" form="upload-video" variant="primary" :disabled="!ready" :status="posting">{{ t('home.post') }}</Button>
    </template>
  </Slideover>
</template>
