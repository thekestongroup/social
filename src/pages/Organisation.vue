<script setup lang="ts">
// What the organisation allows in Keston Social. In the real thing this
// lives in Keston Admin; here so the mockup can show the effect.
import { Info } from '@lucide/vue'
import { Alert, Card, PageHeader, PageSection, RadioGroup, SettingsRow, Switch } from '@thekestongroup/ui'
import { account, policy } from '../mock'
</script>

<template>
  <div>
    <PageSection padding="sm" width="narrow" as="div">
      <PageHeader title="Organisation settings" description="What people at Example Ltd can see and do in Keston Social when they’re signed in with their organisation account." />
    </PageSection>
    <PageSection v-if="account === 'personal'" padding="sm" width="narrow" as="div">
      <Alert :icon="Info" description="Switch to your Example Ltd account to see these settings." />
    </PageSection>
    <PageSection v-else padding="sm" width="narrow" as="div">
      <div class="flex flex-col gap-4">
        <Alert :icon="Info" description="Mockup only: in the real app these settings are in Keston Admin. Change them and the app changes straight away." />
        <Card title="Video" :heading-level="2" padding="md">
          <RadioGroup
            v-model="policy.video"
            label="Videos people can watch"
            :options="[
              { label: 'Only Example Ltd’s own videos', value: 'off' },
              { label: 'Tutorials and guides', value: 'learning', description: 'Long how-to videos, including Keston’s user guides.' },
              { label: 'All videos', value: 'all' },
            ]"
          />
        </Card>
        <Card title="Features" :heading-level="2" padding="md">
          <div class="flex flex-col divide-y divide-ink/10">
            <SettingsRow class="py-3" label="Posts from everyone" description="Anyone can post to the Home feed. Off: only announcements.">
              <Switch v-model="policy.posts" label="Posts from everyone" hide-label />
            </SettingsRow>
            <SettingsRow class="py-3" label="Public posts" description="Posts and photos from people outside Example Ltd in the Home feed.">
              <Switch v-model="policy.public" label="Public posts" hide-label />
            </SettingsRow>
            <SettingsRow class="py-3" label="Shorts" description="Short vertical videos.">
              <Switch v-model="policy.shorts" label="Shorts" hide-label />
            </SettingsRow>
            <SettingsRow class="py-3" label="People outside Example Ltd" description="Message guests and join spaces with other organisations.">
              <Switch v-model="policy.outside" label="People outside Example Ltd" hide-label />
            </SettingsRow>
          </div>
        </Card>
      </div>
    </PageSection>
  </div>
</template>
