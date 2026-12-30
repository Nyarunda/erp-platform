<script setup lang="ts">
import { reactive } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { call } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import { useSession } from '../stores/session'
import { useAction } from '../useAction'

// Only a picture, not real figures.
const bars = [34, 38, 45, 40, 49, 53, 51, 55, 61, 67, 78, 100]

const remembered = 'organisation'
const form = reactive({ organisation: localStorage.getItem(remembered) ?? '', email: '', password: '', code: '' })
const { busy, error, run } = useAction()
const session = useSession()
const route = useRoute()
const router = useRouter()

async function signIn() {
  const done = await run(async () => {
    await call('POST', 'sign-in', form)
    await session.load()
  })
  form.code = ''
  if (!done) return
  localStorage.setItem(remembered, form.organisation)
  const next = route.query.next
  await router.replace(typeof next === 'string' && next.startsWith('/') ? next : '/')
}
</script>

<template>
  <div class="grid min-h-dvh lg:grid-cols-2">
    <div class="grid place-items-center px-4 py-10">
      <div class="w-full max-w-90">
        <h1 class="text-2xl font-semibold tracking-tight">Sign in</h1>
        <p class="hint">Have your phone ready for the code.</p>
        <ErrorNote :text="error" />
        <form class="mt-6 space-y-4" @submit.prevent="signIn">
          <label class="label">
            Organisation code
            <input v-model="form.organisation" class="input" name="organisation" autocomplete="organization" autocapitalize="none" required />
          </label>
          <label class="label">
            Email
            <input v-model="form.email" class="input" name="email" type="email" autocomplete="username" required />
          </label>
          <label class="label">
            Password
            <input v-model="form.password" class="input" name="password" type="password" autocomplete="current-password" required />
          </label>
          <label class="label">
            6-digit code
            <input v-model="form.code" class="input" name="code" inputmode="numeric" autocomplete="one-time-code" maxlength="7" required aria-describedby="code-hint" />
          </label>
          <p id="code-hint" class="hint">From your authenticator app.</p>
          <button class="button min-h-11! w-full" :disabled="busy">Sign in</button>
        </form>
        <p class="mt-6 text-muted-foreground">Lost your password or phone? Ask your administrator for a new set-up link.</p>
        <p class="mt-2"><RouterLink to="/status" class="link">System status</RouterLink></p>
      </div>
    </div>
    <div class="hidden flex-col justify-between bg-[#171717] p-12 text-[#fafafa] lg:flex">
      <p class="flex items-center gap-2.5 font-medium">
        <img src="/icon.svg" alt="" class="size-8" />ERP platform
      </p>
      <div class="flex h-64 items-end gap-2.5 border-b border-[#525252]" aria-hidden="true">
        <span
          v-for="(height, i) in bars"
          :key="i"
          class="flex-1 rounded-t last:bg-[#fafafa]"
          :class="{ 'bg-[#404040]': i < bars.length - 1 }"
          :style="{ height: `${height}%` }"
        ></span>
      </div>
      <p class="max-w-md text-3xl leading-10 font-medium tracking-tight text-balance">
        Every figure traces back to the entry that made it.
      </p>
    </div>
  </div>
</template>
