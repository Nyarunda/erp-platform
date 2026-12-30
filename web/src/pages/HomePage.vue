<script setup lang="ts">
import { useSession } from '../stores/session'

const session = useSession()
</script>

<template>
  <template v-if="session.me">
    <h1 class="text-2xl font-semibold">Welcome, {{ session.me.name }}</h1>
    <h2 class="mt-8 text-lg font-semibold">Your companies</h2>
    <ul v-if="session.me.companies.length" class="card mt-3 divide-y divide-slate-100 py-1! sm:py-2!">
      <li v-for="c in session.me.companies" :key="c.id" class="flex justify-between gap-4 py-3">
        <span>{{ c.name }}</span>
        <span class="text-slate-600">{{ c.code }}, {{ c.currency }}</span>
      </li>
    </ul>
    <p v-else class="mt-3 text-slate-600">
      <template v-if="session.can('companies.manage')">
        There are no companies yet. <RouterLink to="/companies" class="text-teal-700 underline">Add the first one</RouterLink>
      </template>
      <template v-else>You have no companies yet. Ask your administrator for access.</template>
    </p>
  </template>
</template>
