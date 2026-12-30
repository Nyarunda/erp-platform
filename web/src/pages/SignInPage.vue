<script setup lang="ts">
import { reactive } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { call } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import { useSession } from '../stores/session'
import { useAction } from '../useAction'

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
  <div class="mx-auto max-w-sm">
    <h1 class="text-2xl font-semibold">Sign in</h1>
    <ErrorNote :text="error" />
    <form class="card mt-6 space-y-4" @submit.prevent="signIn">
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
      <button class="button w-full" :disabled="busy">Sign in</button>
    </form>
    <p class="mt-4 text-sm text-slate-600">
      Lost your password or phone? Ask your administrator for a new set-up link.
    </p>
    <p class="mt-2 text-sm"><RouterLink to="/status" class="text-teal-700 underline">System status</RouterLink></p>
  </div>
</template>
