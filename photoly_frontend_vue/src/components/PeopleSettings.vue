<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { usePeopleStore, peopleLabel } from '@/stores/people'
import InfoTip from '@/components/InfoTip.vue'
import { Button } from '@/components/ui/button'
import { Trash2 } from '@lucide/vue'
import {
  AlertDialog,
  AlertDialogContent,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogCancel,
} from '@/components/ui/alert-dialog'
const store = usePeopleStore(),
  confirm = ref(false),
  busy = ref(false),
  error = ref('')
onMounted(() => store.refresh())
async function run(fn: () => Promise<void>) {
  busy.value = true
  error.value = ''
  try {
    await fn()
    confirm.value = false
  } catch {
    error.value = 'Could not save People settings. Please retry.'
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <div class="flex flex-col gap-3 text-sm">
    <div class="flex items-center gap-2">
      <label class="flex items-center gap-2 font-medium"
        ><input
          type="checkbox"
          aria-label="People for my library"
          class="accent-primary size-4"
          :checked="store.preference?.enabled"
          :disabled="busy || (!store.preference?.available && !store.preference?.enabled)"
          @change="
            run(() => store.change({ enabled: ($event.target as HTMLInputElement).checked }))
          "
        />People</label
      >
      <InfoTip label="People" doc="/features/people">
        Find faces in photos, group people, and keep the names and corrections you choose. Only you
        can see your people.
      </InfoTip>
    </div>
    <div class="flex flex-col gap-3 pl-6">
      <p v-if="store.preference?.reason" role="status">
        {{ peopleLabel(store.preference.reason) }}
      </p>
      <template v-if="store.preference?.enabled && store.status">
        <div
          role="progressbar"
          aria-label="People indexing progress"
          aria-valuemin="0"
          :aria-valuemax="store.status.total"
          :aria-valuenow="store.status.ready"
          class="bg-secondary flex h-1 w-full overflow-hidden rounded-full"
        >
          <div
            class="bg-primary transition-[width]"
            :style="{ width: `${(100 * store.status.ready) / Math.max(1, store.status.total)}%` }"
          />
          <div
            class="bg-destructive"
            :style="{ width: `${(100 * store.status.failed) / Math.max(1, store.status.total)}%` }"
          />
        </div>
        <div class="text-muted-foreground flex flex-col gap-1 text-xs">
          <p>
            {{ store.status.ready }} / {{ store.status.total }} photos processed ·
            {{ store.status.failed }} failed
          </p>
          <p v-if="store.device">
            This device: {{ store.device === 'webgpu' ? 'WebGPU' : 'Browser CPU' }}
          </p>
          <p v-if="store.status.waitReason && !store.preference?.reason" role="status">
            {{ peopleLabel(store.status.waitReason) }}
          </p>
          <p v-if="store.message" role="status">{{ store.message }}</p>
        </div>
      </template>
      <p v-if="error || store.error" role="alert" class="text-destructive">
        {{ error || store.error }}
      </p>
      <div class="flex flex-wrap gap-2">
        <template v-if="store.preference?.enabled && store.status">
          <Button
            variant="outline"
            :disabled="busy"
            @click="run(() => store.change({ paused: !store.preference?.paused }))"
            >{{ store.preference?.paused ? 'Resume processing' : 'Pause processing' }}</Button
          ><Button variant="outline" :disabled="busy" @click="run(store.retry)"
            >Retry failed photos</Button
          >
        </template>
        <Button
          variant="ghost"
          class="text-destructive hover:text-destructive ml-auto has-[>svg]:px-2"
          @click="confirm = true"
          ><Trash2 />Delete all face data</Button
        >
      </div>
    </div>
    <AlertDialog :open="confirm" @update:open="confirm = $event"
      ><AlertDialogContent
        ><AlertDialogHeader
          ><AlertDialogTitle>Delete all face data?</AlertDialogTitle
          ><AlertDialogDescription
            >This deletes people, names, face embeddings and manual corrections, and turns People
            off. Your photos stay in your library.</AlertDialogDescription
          ></AlertDialogHeader
        ><AlertDialogFooter
          ><AlertDialogCancel :disabled="busy">Cancel</AlertDialogCancel
          ><Button variant="destructive" :disabled="busy" @click="run(store.clear)"
            >Delete all face data</Button
          ></AlertDialogFooter
        ></AlertDialogContent
      ></AlertDialog
    >
  </div>
</template>
