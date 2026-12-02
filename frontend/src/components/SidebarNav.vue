<script setup lang="ts">
import {
  Bot,
  Database,
  FileArchive,
  Info,
  Lock,
  Network,
  Search,
  Server,
  ShieldCheck,
  Sparkles,
} from 'lucide-vue-next'
import logoUrl from '../assets/tejonmap-logo.png'
import type { NavTab } from '../stores/app'

defineProps<{
  activeTab: NavTab
  vaultUnlocked: boolean
  passphraseEnabled: boolean
}>()

const emit = defineEmits<{
  (e: 'select-tab', tab: NavTab): void
  (e: 'open-bundle'): void
  (e: 'open-ai-settings'): void
  (e: 'open-passphrase'): void
  (e: 'open-about'): void
}>()

const navItems: Array<{ id: NavTab; label: string; icon: typeof Server }> = [
  { id: 'map', label: 'Mapa de Arquitectura', icon: Network },
  { id: 'explorer', label: 'Explorador', icon: Search },
  { id: 'servers', label: 'Servidores & Seguridad', icon: Server },
  { id: 'context', label: 'Constructor Contexto IA', icon: Sparkles },
]
</script>

<template>
  <aside class="flex w-64 shrink-0 flex-col justify-between bg-tejon-navy px-4 py-5 text-white">
    <div class="space-y-6">
      <div class="flex items-center gap-3 border-b border-white/10 pb-4">
        <img
          :src="logoUrl"
          alt="TejonMap logo"
          class="h-10 w-10 rounded-lg border border-tejon-emerald/40 object-cover"
        />
        <div class="min-w-0">
          <h1 class="truncate text-lg font-semibold tracking-tight text-white">TejonMap</h1>
          <p class="truncate text-xs text-slate-300">Read-Only DB Discovery</p>
        </div>
      </div>

      <nav aria-label="Navegación principal" class="space-y-1">
        <button
          v-for="item in navItems"
          :key="item.id"
          type="button"
          :data-testid="`nav-${item.id}`"
          class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left text-sm font-medium transition-colors"
          :class="
            activeTab === item.id
              ? 'bg-tejon-emerald-dark text-white shadow-sm'
              : 'text-slate-200 hover:bg-white/10 hover:text-white'
          "
          @click="emit('select-tab', item.id)"
        >
          <component :is="item.icon" class="h-4 w-4 shrink-0" />
          <span class="truncate">{{ item.label }}</span>
        </button>
      </nav>

      <div class="space-y-1 border-t border-white/10 pt-4">
        <p class="px-3 text-[11px] font-semibold uppercase tracking-wider text-slate-400">
          Herramientas
        </p>
        <button
          type="button"
          data-testid="nav-bundle-modal"
          class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left text-sm text-slate-200 transition-colors hover:bg-white/10 hover:text-white"
          @click="emit('open-bundle')"
        >
          <FileArchive class="h-4 w-4 shrink-0 text-tejon-emerald" />
          <span class="truncate">Paquete de Equipo</span>
        </button>
        <button
          type="button"
          data-testid="nav-ai-settings"
          class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left text-sm text-slate-200 transition-colors hover:bg-white/10 hover:text-white"
          @click="emit('open-ai-settings')"
        >
          <Bot class="h-4 w-4 shrink-0 text-tejon-emerald" />
          <span class="truncate">Proveedor IA (BYOK)</span>
        </button>
        <button
          type="button"
          data-testid="nav-vault-passphrase"
          class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left text-sm text-slate-200 transition-colors hover:bg-white/10 hover:text-white"
          @click="emit('open-passphrase')"
        >
          <Lock class="h-4 w-4 shrink-0 text-slate-300" />
          <span class="truncate">
            {{ passphraseEnabled ? 'Bóveda protegida' : 'Proteger bóveda' }}
          </span>
        </button>
        <button
          type="button"
          data-testid="nav-about-btn"
          class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left text-sm text-slate-200 transition-colors hover:bg-white/10 hover:text-white"
          @click="emit('open-about')"
        >
          <Info class="h-4 w-4 shrink-0 text-tejon-emerald" />
          <span class="truncate">Acerca de</span>
        </button>
      </div>
    </div>

    <div class="space-y-2 border-t border-white/10 pt-4">
      <div
        data-testid="readonly-shield-indicator"
        class="rounded-lg border border-tejon-emerald/40 bg-tejon-emerald/15 p-3 text-xs"
      >
        <div class="flex items-center gap-2 font-semibold text-emerald-300">
          <ShieldCheck class="h-4 w-4 shrink-0 text-tejon-emerald" />
          <span>Escudo Solo Lectura: ACTIVO</span>
        </div>
        <p class="mt-1 leading-relaxed text-slate-300">
          Escrituras, <code class="text-emerald-200">DELETE</code> y DDL bloqueados incondicionalmente en tiempo de ejecución sin importar credenciales.
        </p>
      </div>

      <div class="flex items-center justify-between px-1 text-[11px] text-slate-400">
        <span class="flex items-center gap-1">
          <Database class="h-3.5 w-3.5" />
          SQLite cifrado local
        </span>
        <span :class="vaultUnlocked ? 'text-emerald-300' : 'text-amber-300'">
          {{ vaultUnlocked ? 'Desbloqueada' : 'Bloqueada' }}
        </span>
      </div>
    </div>
  </aside>
</template>
