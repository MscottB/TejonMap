<script setup lang="ts">
import { ShieldAlert } from 'lucide-vue-next'

withDefaults(
  defineProps<{
    message: string
    testId?: string
    variant?: 'amber' | 'red'
    role?: 'status' | 'alert'
  }>(),
  {
    testId: undefined,
    variant: 'amber',
    role: 'status',
  }
)
</script>

<template>
  <div
    :role="role"
    :data-testid="testId"
    class="flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3 py-2 text-xs font-medium"
    :class="
      variant === 'red'
        ? 'border-red-300 bg-red-50 text-red-900'
        : 'border-amber-300 bg-amber-50 text-amber-950'
    "
  >
    <div class="flex min-w-0 flex-1 items-start gap-2">
      <ShieldAlert
        class="mt-0.5 h-4 w-4 shrink-0"
        :class="variant === 'red' ? 'text-red-700' : 'text-amber-700'"
        aria-hidden="true"
      />
      <span class="leading-relaxed">{{ message }}</span>
    </div>
    <slot />
  </div>
</template>
