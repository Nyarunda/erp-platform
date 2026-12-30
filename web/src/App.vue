<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import ErrorNote from './components/ErrorNote.vue'
import { routes } from './router'
import { useSession } from './stores/session'
import { useAction } from './useAction'

const session = useSession()
const router = useRouter()
const { busy, error, run } = useAction()

const menu = computed(() =>
  routes.filter((r) => r.meta?.menu && (!r.meta.permission || session.canIn(r.meta.permission))),
)

async function signOut() {
  if (await run(session.signOut)) await router.push('/sign-in')
}
</script>

<template>
  <div class="min-h-screen bg-slate-50 text-slate-900">
    <header class="border-b border-slate-200 bg-white">
      <div class="mx-auto flex max-w-5xl flex-wrap items-center gap-x-6 gap-y-2 px-4 py-3 sm:px-6">
        <RouterLink to="/" class="py-1 font-semibold">{{ session.me?.organisation ?? 'ERP platform' }}</RouterLink>
        <template v-if="session.me">
          <nav aria-label="Main" class="order-last flex w-full flex-wrap gap-x-5 gap-y-1 sm:order-none sm:w-auto sm:flex-1">
            <RouterLink
              v-for="item in menu"
              :key="item.path"
              :to="item.path"
              class="border-b-2 border-transparent py-1 text-slate-600 hover:text-slate-900"
              exact-active-class="border-teal-700! text-slate-900!"
            >
              {{ item.meta?.menu }}
            </RouterLink>
          </nav>
          <div class="ml-auto flex items-center gap-3">
            <span class="text-sm text-slate-600">{{ session.me.name }}</span>
            <button type="button" class="button-plain button-small" :disabled="busy" @click="signOut">Sign out</button>
          </div>
        </template>
      </div>
    </header>
    <main class="mx-auto max-w-5xl px-4 py-8 sm:px-6">
      <ErrorNote :text="error" />
      <RouterView />
    </main>
  </div>
</template>
