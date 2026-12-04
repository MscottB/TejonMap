import { computed, type ComputedRef } from 'vue'
import { useAppStore } from '../stores/app'
import type { EnterprisePolicy } from '../types/models'

/** Returns the reactive machine-level enterprise policy from appStore. */
export function useEnterprisePolicy(): ComputedRef<EnterprisePolicy> {
  const appStore = useAppStore()
  return computed(() => appStore.enterprisePolicy)
}
