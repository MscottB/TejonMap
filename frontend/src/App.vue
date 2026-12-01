<script setup lang="ts">
import { ShieldCheck } from 'lucide-vue-next'
</script>

<template>
  <div class="flex min-h-screen bg-slate-50 text-slate-900">
    <aside class="flex w-60 flex-col bg-tejon-navy px-4 py-5 text-white">
      <div class="flex items-center gap-2.5">
        <span class="inline-flex h-8 w-8 items-center justify-center rounded-lg bg-tejon-emerald text-white">
          <ShieldCheck class="h-5 w-5" />
        </span>
        <div>
          <h1 class="text-lg font-semibold tracking-tight text-white">TejonMap</h1>
          <p class="text-xs text-slate-300">Read-Only DB Discovery</p>
        </div>
      </div>
    </aside>

    <main class="flex-1 p-8">
      <div class="rounded-xl border border-slate-200 bg-white p-6 shadow-sm">
        <h2 class="text-base font-semibold text-tejon-navy">TejonMap</h2>
        <p class="mt-1 text-sm text-slate-600">
          Entorno inicializado para descubrimiento de solo lectura en SQL Server y PostgreSQL.
        </p>
      </div>
    </main>
  </div>
</template>
