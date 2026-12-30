<script setup lang="ts">
import { useSession } from '../stores/session'

const session = useSession()
</script>

<template>
  <template v-if="session.me">
    <h1 class="page-title">Welcome, {{ session.me.name }}</h1>
    <p class="hint">Your companies in {{ session.me.organisation }}.</p>
    <ul v-if="session.me.companies.length" class="mt-6 grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      <li v-for="c in session.me.companies" :key="c.id" class="card bg-linear-to-t from-muted/60 to-card">
        <span class="flex items-center justify-between gap-3">
          <span class="font-mono text-xs text-muted-foreground">{{ c.code }}</span>
          <span class="badge">{{ c.currency }}</span>
        </span>
        <span class="mt-4 block text-lg font-medium tracking-tight">{{ c.name }}</span>
        <RouterLink v-if="session.canIn('accounts.view', c.id)" :to="{ path: '/accounts', query: { company: c.id } }" class="link mt-3 inline-block">
          Accounts
        </RouterLink>
      </li>
    </ul>
    <p v-else class="mt-6 text-muted-foreground">
      <template v-if="session.can('companies.manage')">
        There are no companies yet. <RouterLink to="/companies" class="link">Add the first one</RouterLink>
      </template>
      <template v-else>You have no companies yet. Ask your administrator for access.</template>
    </p>
  </template>
</template>
