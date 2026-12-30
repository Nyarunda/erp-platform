<script setup lang="ts">
import { Bell, Menu, Moon, PanelLeft, Sun, SunMoon } from '@lucide/vue'
import { computed, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import ErrorNote from './components/ErrorNote.vue'
import MainMenu from './components/MainMenu.vue'
import ProgressWindow from './components/ProgressWindow.vue'
import ToastList from './components/ToastList.vue'
import { useNotifications } from './stores/notifications'
import { useSession } from './stores/session'
import { nextTheme, theme } from './theme'
import { useAction } from './useAction'

const session = useSession()
const route = useRoute()
const router = useRouter()
const { busy, error, run } = useAction()

const framed = computed(() => !!session.me && !route.meta.bare)
const icons = { automatic: SunMoon, light: Sun, dark: Moon }

// On a wide screen the menu can be put away. On a narrow one it opens over the page.
const place = 'menu'
const hidden = ref(localStorage.getItem(place) === 'hidden')
const opened = ref(false)
watch(() => route.fullPath, () => (opened.value = false))

function hide() {
  hidden.value = !hidden.value
  localStorage.setItem(place, hidden.value ? 'hidden' : 'shown')
}

// The bell looks again on every page and once a minute.
const news = useNotifications()
const look = () => framed.value && void news.count()
watch(() => [framed.value, route.path], look, { immediate: true })
const timer = setInterval(() => !document.hidden && look(), 60_000)
onUnmounted(() => clearInterval(timer))

async function signOut() {
  if (await run(session.signOut)) await router.push('/sign-in')
}
</script>

<template>
  <div class="flex min-h-screen" @keydown.esc="opened = false">
    <template v-if="framed">
      <div v-if="opened" class="fixed inset-0 z-20 bg-black/50 lg:hidden" @click="opened = false"></div>
      <aside
        id="menu"
        class="print:hidden! inset-y-0 left-0 z-30 h-dvh w-68 max-w-[85vw] shrink-0 border-r border-border bg-sidebar"
        :class="[opened ? 'fixed block' : 'hidden', hidden ? 'lg:hidden' : 'lg:sticky lg:top-0 lg:block']"
      >
        <MainMenu :busy="busy" @sign-out="signOut" />
      </aside>
    </template>
    <div class="flex min-w-0 flex-1 flex-col">
      <header v-if="framed" class="flex min-h-12 items-center gap-2 border-b border-border px-2 sm:px-4 print:hidden">
        <button type="button" class="button-icon lg:hidden" aria-label="Open the menu" aria-controls="menu" :aria-expanded="opened" @click="opened = true">
          <Menu class="size-4" aria-hidden="true" />
        </button>
        <button type="button" class="button-icon hidden! lg:grid!" aria-label="Show or hide the menu" aria-controls="menu" :aria-expanded="!hidden" @click="hide">
          <PanelLeft class="size-4" aria-hidden="true" />
        </button>
        <span class="min-w-0 flex-1 truncate font-medium lg:invisible">{{ session.me?.organisation }}</span>
        <RouterLink to="/notifications" class="button-icon relative" :aria-label="news.unread ? `Notifications, ${news.unread} unread` : 'Notifications'" title="Notifications">
          <Bell class="size-4" aria-hidden="true" />
          <span v-if="news.unread" class="absolute top-0.5 right-0.5 grid h-4 min-w-4 place-items-center rounded-full bg-primary px-1 text-[10px] font-semibold text-primary-foreground tabular-nums" aria-hidden="true">
            {{ news.unread > 99 ? '99+' : news.unread }}
          </span>
        </RouterLink>
        <button type="button" class="button-icon" :aria-label="`Colours: ${theme}. Change`" :title="`Colours: ${theme}`" @click="nextTheme">
          <component :is="icons[theme]" class="size-4" aria-hidden="true" />
        </button>
      </header>
      <p v-else-if="!route.meta.bare" class="flex min-h-12 items-center border-b border-border px-4 sm:px-6">
        <RouterLink to="/" class="font-medium">ERP platform</RouterLink>
      </p>
      <main class="flex-1" :class="{ 'mx-auto w-full max-w-7xl p-4 sm:p-6': !route.meta.full }">
        <ErrorNote :text="error" />
        <RouterView />
      </main>
    </div>
    <ProgressWindow />
    <ToastList />
  </div>
</template>
