<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { call, type Notification } from '../api'
import { timeName } from '../approvals'
import ErrorNote from '../components/ErrorNote.vue'
import { useNotifications } from '../stores/notifications'
import { useAction } from '../useAction'

const pageSize = 50 // the server sends at most this many
const news = useNotifications()
const router = useRouter()
const { busy, error, run } = useAction()
const list = ref<Notification[]>()
const hasOlder = ref(false)

const load = (before?: number) =>
  run(async () => {
    const rows = await call<Notification[]>('GET', before ? `notifications?before=${before}` : 'notifications')
    list.value = before ? [...list.value!, ...rows] : rows
    hasOlder.value = rows.length === pageSize
  })
void load()

const markRead = async (id: number, andOlder: boolean) => {
  await call('POST', 'notifications/read', { id, andOlder })
  for (const n of list.value!) if (n.id === id || (andOlder && n.id < id)) n.read = true
  await news.count()
}
const open = async (n: Notification) => {
  if (n.read || (await run(() => markRead(n.id, false)))) await router.push(n.link)
}
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-3">
    <h1 class="page-title">Notifications</h1>
    <button v-if="news.unread && list?.length" type="button" class="button-plain" :disabled="busy" @click="run(() => markRead(list![0]!.id, true))">Mark all as read</button>
  </div>
  <ErrorNote :text="error" />
  <p v-if="list && !list.length" class="hint mt-6">Nothing yet. You are told here when something waits for you.</p>
  <ul v-if="list?.length" class="card mt-4 divide-y divide-border p-0!">
    <li v-for="n in list" :key="n.id">
      <button type="button" class="flex w-full cursor-pointer items-start gap-3 px-4 py-3 text-left hover:bg-muted/50" :disabled="busy" @click="open(n)">
        <span class="mt-1.5 size-2 shrink-0 rounded-full" :class="n.read ? 'bg-transparent' : 'bg-brand'" aria-hidden="true"></span>
        <span class="min-w-0 flex-1">
          <span class="block" :class="{ 'font-medium': !n.read }">{{ n.title }}<span v-if="!n.read" class="sr-only">, unread</span></span>
          <span class="block text-muted-foreground">{{ n.detail }}</span>
        </span>
        <span class="text-xs whitespace-nowrap text-muted-foreground">{{ timeName(n.at) }}</span>
      </button>
    </li>
  </ul>
  <button v-if="hasOlder" type="button" class="button-plain mt-4" :disabled="busy" @click="load(list!.at(-1)!.id)">Show older</button>
</template>
