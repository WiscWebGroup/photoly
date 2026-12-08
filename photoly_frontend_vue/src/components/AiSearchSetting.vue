<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import InfoTip from '@/components/InfoTip.vue'
import { aiCall, aiMessage } from '@/lib/ai'
import { useBrowserAiStore } from '@/stores/browserAi'

const store = useBrowserAiStore(),
  busy = ref(false),
  error = ref('')
// Why the admin side rules this out ('' when the user may choose).
const blocked = computed(() => {
  const caps = store.capabilities
  if (!caps) return ''
  if (!caps.globalEnabled) return 'disabled'
  return !caps.enabled || caps.searchAllowed === false ? 'not_enabled_for_user' : ''
})
const on = computed(
  () => !!store.capabilities && !blocked.value && store.capabilities.searchOn !== false,
)
onMounted(() => store.refreshCapabilities(true))
async function change(search: boolean) {
  busy.value = true
  error.value = ''
  try {
    await aiCall({ method: 'put', url: '/ai/preference', data: { search } })
    await store.refreshCapabilities(true)
  } catch (e) {
    error.value = aiMessage(e)
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <div class="flex flex-col gap-2 text-sm">
    <div class="flex items-center gap-2">
      <label class="flex items-center gap-2 font-medium"
        ><input
          type="checkbox"
          class="accent-primary size-4"
          :checked="on"
          :disabled="busy || !store.capabilities || !!blocked"
          @click.prevent="change(!on)"
        />AI search</label
      >
      <InfoTip label="AI search">
        Search your library by description or by a similar photo. Turning it off hides these
        searches for you; photos may still be processed for your other AI features.
      </InfoTip>
    </div>
    <p v-if="blocked" role="status" class="pl-6">{{ aiMessage(blocked) }}</p>
    <p v-if="error" role="alert" class="text-destructive pl-6">{{ error }}</p>
  </div>
</template>
