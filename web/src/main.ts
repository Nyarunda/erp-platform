import { createPinia } from 'pinia'
import { createApp } from 'vue'
import { whenSignedOut } from './api'
import App from './App.vue'
import { router } from './router'
import { useSession } from './stores/session'
import './style.css'

createApp(App).use(createPinia()).use(router).mount('#app')

whenSignedOut(() => {
  const session = useSession()
  if (!session.me) return
  session.me = null
  void router.push({ path: '/sign-in', query: { next: router.currentRoute.value.fullPath } })
})
