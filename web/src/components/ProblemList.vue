<script setup lang="ts">
import type { ReportProblem } from '../api'
import { problemWords } from '../statements'

/** What is wrong with a statement, with the accounts that cause it. */
defineProps<{ problems: ReportProblem[] }>()
</script>

<template>
  <ul class="mt-2 list-disc space-y-1 pl-5">
    <li v-for="p in problems" :key="p.text">
      {{ problemWords(p) }}
      <ul v-if="p.accounts.length" class="max-h-60 overflow-y-auto">
        <li v-for="a in p.accounts" :key="a">{{ a }}</li>
      </ul>
    </li>
  </ul>
</template>
