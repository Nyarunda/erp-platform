import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useSession } from './stores/session'

/** The company that a page shows: the one in the address, or else the first where the user has the permission. */
export function useCompany(permission: string) {
  const session = useSession()
  const companies = computed(() => (session.me?.companies ?? []).filter((c) => session.canIn(permission, c.id)))
  const asked = Number(useRoute().query.company)
  const companyId = ref((companies.value.find((c) => c.id === asked) ?? companies.value[0])?.id)
  const company = computed(() => companies.value.find((c) => c.id === companyId.value))
  /** Hides what the user cannot do in this company. The server makes the real check. */
  const may = (what: string) => companyId.value !== undefined && session.canIn(what, companyId.value)
  return { companies, companyId, company, may }
}
