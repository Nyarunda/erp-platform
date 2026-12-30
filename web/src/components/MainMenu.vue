<script setup lang="ts">
import { LogOut } from '@lucide/vue'
import { computed } from 'vue'
import { menuGroups, routes } from '../router'
import { useSession } from '../stores/session'

defineProps<{ busy: boolean }>()
defineEmits<{ signOut: [] }>()
const session = useSession()

const groups = computed(() => {
  const items = routes.filter((r) => r.meta?.menu && (!r.meta.permission || session.canIn(r.meta.permission)))
  return menuGroups
    .map((name) => ({ name, items: items.filter((r) => (r.meta?.group ?? '') === name) }))
    .filter((g) => g.items.length)
})
const initials = (name = '') =>
  name.split(/\s+/).filter(Boolean).slice(0, 2).map((word) => word[0]!.toUpperCase()).join('')
</script>

<template>
  <div class="flex h-full flex-col gap-2 p-2">
    <RouterLink to="/" class="flex items-center gap-2.5 rounded-lg p-2 hover:bg-accent">
      <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-brand text-xs font-semibold text-white" aria-hidden="true">
        {{ initials(session.me?.organisation) }}
      </span>
      <span class="min-w-0 truncate font-medium">{{ session.me?.organisation }}</span>
    </RouterLink>
    <nav aria-label="Main" class="min-h-0 flex-1 overflow-y-auto">
      <div v-for="g in groups" :key="g.name">
        <p v-if="g.name" class="px-2 pt-4 pb-1.5 text-xs font-medium text-muted-foreground">{{ g.name }}</p>
        <RouterLink
          v-for="item in g.items"
          :key="item.path"
          :to="item.path"
          class="mb-0.5 flex min-h-8 items-center gap-2 rounded-lg px-2 hover:bg-accent pointer-coarse:min-h-11"
          exact-active-class="bg-accent font-medium"
        >
          <component :is="item.meta?.icon" class="size-4 shrink-0" aria-hidden="true" />{{ item.meta?.menu }}
        </RouterLink>
      </div>
    </nav>
    <div class="flex items-center gap-2.5 border-t border-border px-2 pt-2">
      <span class="grid size-8 shrink-0 place-items-center rounded-[10px] bg-accent text-xs font-medium" aria-hidden="true">
        {{ initials(session.me?.name) }}
      </span>
      <span class="min-w-0 flex-1">
        <span class="block truncate font-medium">{{ session.me?.name }}</span>
        <span class="block truncate text-xs text-muted-foreground">{{ session.me?.email }}</span>
      </span>
      <button type="button" class="button-icon" aria-label="Sign out" title="Sign out" :disabled="busy" @click="$emit('signOut')">
        <LogOut class="size-4" aria-hidden="true" />
      </button>
    </div>
  </div>
</template>
