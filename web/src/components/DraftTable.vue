<script setup lang="ts">
import { ref } from 'vue'
import type { Draft } from '../api'
import { approvalStatuses } from '../approvals'
import { dayName, draftName, draftTotal } from '../journals'

defineProps<{ drafts: Draft[]; companyId: number; currency?: string; busy: boolean }>()
const emit = defineEmits<{ remove: [draft: Draft] }>()
const removing = ref<number>()

function remove(d: Draft) {
  removing.value = undefined
  emit('remove', d)
}
</script>

<template>
  <table class="table">
    <thead>
      <tr><th>What for</th><th>Date</th><th>Saved by</th><th class="text-right!">Debits, {{ currency }}</th><th><span class="sr-only">Actions</span></th></tr>
    </thead>
    <tbody>
      <tr v-for="d in drafts" :key="d.id">
        <td><RouterLink class="link" :to="{ path: '/journals/new', query: { company: companyId, draft: d.id } }">{{ draftName(d) }}</RouterLink>
          <RouterLink v-if="d.approval && d.approval.status !== 'withdrawn'" class="badge ml-1.5" :class="approvalStatuses[d.approval.status]?.badge" :to="`/approvals/${d.approval.requestId}`">{{ approvalStatuses[d.approval.status]?.name }}</RouterLink>
        </td>
        <td class="whitespace-nowrap">{{ d.date && dayName(d.date) }}</td>
        <td>{{ d.savedBy }}</td>
        <td class="text-right">{{ draftTotal(d) }}</td>
        <td>
          <div v-if="removing === d.id" class="flex flex-wrap items-center justify-end gap-2">
            <span>Remove this draft?</span>
            <button type="button" class="button button-small" :disabled="busy" @click="remove(d)">Remove</button>
            <button type="button" class="button-plain button-small" @click="removing = undefined">Keep</button>
          </div>
          <div v-else class="flex justify-end">
            <button type="button" class="button-plain button-small" :aria-label="`Remove draft ${d.description}`" @click="removing = d.id">Remove</button>
          </div>
        </td>
      </tr>
    </tbody>
  </table>
</template>
