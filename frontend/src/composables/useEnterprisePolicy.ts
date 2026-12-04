import { getActivePinia } from 'pinia'
import { computed, type ComputedRef } from 'vue'
import { EMPTY_ENTERPRISE_POLICY, useAppStore } from '../stores/app'
import type { EnterprisePolicy } from '../types/models'

/** Returns a reactive EnterprisePolicy view even in isolated component tests without Pinia. */
export function useEnterprisePolicy(): ComputedRef<EnterprisePolicy> {
  const appStore = getActivePinia() ? useAppStore() : null
  return computed(() => appStore?.enterprisePolicy ?? EMPTY_ENTERPRISE_POLICY)
}
