<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { call, type Setup } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import QrCode from '../components/QrCode.vue'
import { useSession } from '../stores/session'
import { useAction } from '../useAction'

const route = useRoute()
const router = useRouter()
const session = useSession()
const { busy, error, run } = useAction()

const setup = ref<Setup>()
const form = reactive({ password: '', again: '', code: '' })
const token = computed(() => route.hash.slice(1))
const key = computed(() => setup.value?.secret.match(/.{1,4}/g)?.join(' '))

onMounted(() =>
  run(async () => {
    setup.value = await call<Setup>('POST', 'set-up', { token: token.value })
  }),
)

async function finish() {
  if (form.password !== form.again) {
    error.value = 'The two passwords are not the same.'
    return
  }
  const done = await run(async () => {
    await call('POST', 'set-up/finish', { token: token.value, password: form.password, code: form.code })
    await session.load()
  })
  if (!done) {
    form.code = ''
    return
  }
  localStorage.setItem('organisation', setup.value?.organisationCode ?? '')
  await router.replace('/')
}
</script>

<template>
  <div class="mx-auto max-w-xl">
    <h1 class="text-2xl font-semibold">Set up your sign-in</h1>
    <p v-if="setup" class="mt-2 text-slate-600">{{ setup.name }}, {{ setup.organisation }}</p>
    <ErrorNote v-if="!setup" :text="error" />

    <form v-if="setup" class="mt-6 space-y-6" @submit.prevent="finish">
      <section class="card space-y-4">
        <h2 class="text-lg font-semibold">1. Choose a password</h2>
        <input type="hidden" autocomplete="username" :value="setup.email" />
        <label class="label">
          Password
          <input v-model="form.password" class="input" name="password" type="password" autocomplete="new-password" minlength="12" required aria-describedby="password-hint" />
        </label>
        <p id="password-hint" class="hint">At least 12 characters. A few unrelated words work well.</p>
        <label class="label">
          Password again
          <input v-model="form.again" class="input" name="again" type="password" autocomplete="new-password" required />
        </label>
      </section>

      <section class="card space-y-4">
        <h2 class="text-lg font-semibold">2. Connect an authenticator app</h2>
        <p>
          Install an authenticator app on your phone, such as Google Authenticator or Microsoft Authenticator. In the
          app, add an account and scan this code.
        </p>
        <QrCode :text="setup.address" class="mx-auto w-52" />
        <p class="hint">
          Cannot scan it? Type this key in the app: <span class="font-mono text-slate-900">{{ key }}</span>
        </p>
        <label class="label">
          6-digit code from the app
          <input v-model="form.code" class="input" name="code" inputmode="numeric" autocomplete="one-time-code" maxlength="7" required />
        </label>
      </section>

      <section>
        <h2 class="font-semibold">Next time you sign in</h2>
        <p class="mt-1 text-slate-600">
          Your organisation code is <strong class="text-slate-900">{{ setup.organisationCode }}</strong> and your email
          is <strong class="text-slate-900">{{ setup.email }}</strong>.
        </p>
      </section>

      <ErrorNote :text="error" />
      <button class="button" :disabled="busy">Finish and sign in</button>
    </form>
  </div>
</template>
