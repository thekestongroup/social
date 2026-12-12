<script setup lang="ts">
// Upload: a video or a Short, step by step.
//   1. Which: a Video or a Short (each with its limits).
//   2. The video: it starts uploading as soon as it's picked.
//   3. The details: a title and description (a video), or a description (a Short).
//   4. Posting: waits for the upload to finish if it hasn't, then posts it.
//      Processing (smaller copies for slow connections) happens in the
//      background: you're free to close it, and you're told (a notification
//      on your devices and the bell) when it's live.
import { videoInfo } from '../lib/videoInfo'
import { CircleCheck, Clapperboard, MonitorPlay, Upload } from '@lucide/vue'
import { Button, CardSelect, Input, Progress, Slideover, Spinner, Switch, useNotifications } from '@thekestongroup/ui'
import { computed, ref, watch } from 'vue'
import { api, type Post } from '../lib/api'
import MentionTextArea from './MentionTextArea.vue'
import { uploadVideo } from '../lib/upload'
import { me } from '../lib/session'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ posted: [post: Post] }>()
const { notify } = useNotifications()

const SHORT_SECONDS = 90
const VIDEO_SECONDS = 60 * 60
const step = ref(0)
const kind = ref<'video' | 'short'>('video')
const title = ref('')
const body = ref('')
const everyone = ref(false)
const file = ref<File>()
const mediaId = ref<string>()
const uploading = ref(false)
const sent = ref(0)
const total = ref(0)
let stop: AbortController | undefined
const uploadError = ref('')
const titleError = ref('')
const input = ref<HTMLInputElement>()
const preview = ref<string>()
/** Posting (step 4): what's happened. */
const posted = ref<Post>()
const postError = ref('')
const processing = computed(() => !!posted.value?.attachments[0]?.processing)

const canChoose = computed(() => !!me.value && !me.value.organisation.personal && me.value.can.public)
const percent = computed(() => (total.value ? Math.floor((sent.value / total.value) * 100) : 0))
const steps = computed(() => [t('upload.steps.which'), t('upload.steps.video'), t('upload.steps.details'), t('upload.steps.post')])
const isShort = computed(() => kind.value === 'short')

async function picked(e: Event) {
  const f = (e.target as HTMLInputElement).files?.[0]
  if (!f) return
  file.value = f
  mediaId.value = undefined
  uploadError.value = ''
  if (preview.value) URL.revokeObjectURL(preview.value)
  preview.value = URL.createObjectURL(f)
  const info = await videoInfo(f)
  if (isShort.value && info.duration && info.duration > SHORT_SECONDS) return void (uploadError.value = t('upload.shortTooLong'))
  if (!isShort.value && info.duration && info.duration > VIDEO_SECONDS) return void (uploadError.value = t('upload.videoTooLong'))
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

// Moving on: a video picked (and not too long), a title for a video.
function validateStep(n: number) {
  if (n === 1) {
    if (!file.value) uploadError.value = t('upload.chooseFirst')
    return !!file.value && !uploadError.value
  }
  if (n === 2) {
    titleError.value = !isShort.value && !title.value.trim() ? t('upload.titleNeeded') : ''
    return !titleError.value
  }
  return true
}

// Step 4: post as soon as the upload's done (straight away if it already is).
watch([step, mediaId], () => {
  if (step.value === 3 && mediaId.value && !posted.value && !postError.value) void post()
})
async function post() {
  if (!mediaId.value) return
  postError.value = ''
  try {
    const p = await api.createPost({
      kind: kind.value,
      title: isShort.value ? '' : title.value.trim(),
      body: body.value.trim(),
      attachments: [{ kind: 'video', mediaId: mediaId.value }],
      public: everyone.value,
    })
    posted.value = p
    emit('posted', p)
  } catch (e) {
    postError.value = e instanceof Error ? e.message : String(e)
    notify({ type: 'error', title: t('upload.couldntPost'), description: postError.value })
  }
}

function reset() {
  stop?.abort()
  stop = undefined
  uploading.value = false
  step.value = 0
  kind.value = 'video'
  title.value = body.value = ''
  everyone.value = false
  file.value = mediaId.value = posted.value = undefined
  if (preview.value) URL.revokeObjectURL(preview.value)
  preview.value = undefined
  uploadError.value = titleError.value = postError.value = ''
  if (input.value) input.value.value = ''
}
// Closed once it's posted: ready for the next one.
watch(open, (o) => !o && posted.value && setTimeout(reset, 300))
// A different kind: the video picked may not suit it (a Short's limit), so
// it's picked again.
watch(kind, () => {
  if (!file.value) return
  stop?.abort()
  stop = undefined
  uploading.value = false
  file.value = mediaId.value = undefined
  if (preview.value) URL.revokeObjectURL(preview.value)
  preview.value = undefined
  uploadError.value = ''
})
</script>

<template>
  <Slideover
    v-model:open="open"
    v-model:step="step"
    :title="t('upload.title')"
    :steps="steps"
    :validate-step="validateStep"
    :unsaved-changes="!!file && !posted"
    @discard="reset"
  >
    <template #body>
      <form class="flex flex-col gap-4" @submit.prevent>
        <!-- 1. Which -->
        <CardSelect
          v-if="step === 0"
          v-model="kind"
          :label="t('upload.which')"
          hide-label
          :columns="1"
          :options="[
            { value: 'video', title: t('upload.videoCard'), description: t('upload.videoLimits'), icon: MonitorPlay },
            { value: 'short', title: t('upload.shortCard'), description: t('upload.shortLimits'), icon: Clapperboard },
          ]"
        />

        <!-- 2. The video: uploads as soon as it's picked -->
        <template v-else-if="step === 1">
          <input ref="input" type="file" accept="video/mp4,video/webm,video/quicktime" class="hidden" @change="picked" />
          <video v-if="preview" :src="preview" controls playsinline :class="['rounded-lg bg-black', isShort ? 'mx-auto aspect-9/16 max-h-96' : 'aspect-video w-full']" />
          <Button type="button" :variant="file ? 'basic' : 'primary'" @click="input?.click()">
            <Upload class="size-4" aria-hidden="true" /> {{ file ? t('upload.chooseDifferent') : t('upload.choose') }}
          </Button>
          <div v-if="uploading" class="flex flex-col gap-1">
            <Progress :value="percent" :max="100" :label="t('upload.uploading')" />
            <p class="text-sm text-ink/65">{{ t('upload.progressCarryOn', { percent }) }}</p>
          </div>
          <p v-else-if="mediaId" class="text-sm text-ink/65">{{ t('upload.uploaded') }}</p>
          <p v-if="uploadError" class="text-sm text-red-fg" role="alert">{{ uploadError }}</p>
        </template>

        <!-- 3. The details -->
        <template v-else-if="step === 2">
          <Input v-if="!isShort" v-model="title" :label="t('upload.titleLabel')" :max-length="150" required :error-text="titleError" />
          <MentionTextArea v-model="body" :label="isShort ? t('upload.caption') : t('upload.description')" :helper="t('upload.descriptionHelp')" :max-length="2000" />
          <Switch v-if="canChoose" v-model="everyone" :label="t('home.public')" :description="t('upload.publicDescription')" />
          <p v-if="uploading" class="text-sm text-ink/65">{{ t('upload.stillUploading', { percent }) }}</p>
        </template>

        <!-- 4. Posting -->
        <div v-else class="flex flex-col items-center gap-3 py-8 text-center" aria-live="polite">
          <template v-if="!posted && !postError">
            <Spinner class="size-8" />
            <p class="text-lg font-bold">{{ uploading ? t('upload.waitUploading') : t('upload.posting') }}</p>
            <Progress v-if="uploading" :value="percent" :max="100" :label="t('upload.uploading')" class="w-full" />
            <p class="text-sm text-ink/65">{{ uploading ? t('upload.keepOpen', { percent }) : '' }}</p>
          </template>
          <template v-else-if="posted">
            <CircleCheck class="size-12 text-green-fg" aria-hidden="true" />
            <p class="text-lg font-bold">{{ processing ? t('upload.processingTitle') : isShort ? t('upload.shortLive') : t('upload.videoLive') }}</p>
            <p class="text-ink/65">{{ processing ? t('upload.processingBody') : '' }}</p>
          </template>
          <template v-else>
            <p class="text-red-fg" role="alert">{{ postError }}</p>
            <Button variant="primary" @click="post">{{ t('upload.tryAgain') }}</Button>
          </template>
        </div>
      </form>
    </template>
    <!-- Posting: no going back once it's posted; Done closes it. -->
    <template v-if="step === 3" #footer="{ close }">
      <Button v-if="!posted" @click="step = 2">{{ t('upload.back') }}</Button>
      <Button variant="primary" :disabled="!posted" @click="close">{{ t('upload.done') }}</Button>
    </template>
  </Slideover>
</template>
