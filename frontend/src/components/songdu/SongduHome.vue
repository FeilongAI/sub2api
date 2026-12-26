<template>
  <div class="flex min-h-screen flex-col bg-[#faf9f4] text-[#183c35] dark:bg-[#102523] dark:text-[#eff7ee]">
    <header class="wrap relative z-10 flex items-center justify-between gap-2 py-5">
      <div class="flex items-center gap-2 text-xl font-semibold">
        <img :src="logo" alt="" class="h-9 w-9 object-contain" />
        {{ brandName }}
      </div>
      <nav class="flex items-center gap-2 text-sm sm:gap-5">
        <a v-if="docs" :href="docs" target="_blank" rel="noopener noreferrer" class="hidden hover:underline sm:block">
          {{ t('home.docs') }}
        </a>
        <LocaleSwitcher />
        <button class="p-1" :aria-label="dark ? t('home.switchToLight') : t('home.switchToDark')" @click="$emit('toggleTheme')">
          <Icon :name="dark ? 'sun' : 'moon'" />
        </button>
        <router-link class="rounded-full border border-current px-4 py-2 hover:underline" :to="dashboard || '/login'">
          {{ dashboard ? t('home.dashboard') : t('home.login') }}
        </router-link>
      </nav>
    </header>
    <main class="flex flex-1 flex-col">
      <section class="hero relative flex flex-1 items-center">
        <div class="landscape absolute inset-0" aria-hidden="true"></div>
        <div class="wrap relative py-14">
          <p class="flex items-center gap-3 text-xs font-semibold tracking-[.23em]">
            <span class="h-px w-8 bg-current"></span> SONGDU AI
          </p>
          <h1 class="mb-5 mt-4 flex items-start gap-[.16em] font-bold">
            {{ brandName }}
            <svg aria-hidden="true" viewBox="0 0 32 36" class="mt-[.12em] w-[.34em] -rotate-3">
              <rect x="1" y="1" width="30" height="34" rx="5" fill="#b84931" />
              <path d="M8 16l8-10 8 10m-17 5 9-10 9 10m-9-9v12M6 28q5-3 10-1t10-1"
                stroke="#fff5df" stroke-width="2" fill="none" stroke-linecap="round" stroke-linejoin="round" />
            </svg>
          </h1>
          <p class="mb-2 text-xl font-medium tracking-wide text-[#126857] sm:text-2xl dark:text-[#8fdfc5]">
            {{ t('home.songdu.tagline') }}
          </p>
          <p class="max-w-md text-base leading-8 opacity-85 sm:text-lg">
            {{ subtitle === brandSubtitle ? t('home.songdu.description') : subtitle }}
          </p>
          <div class="mt-8 flex flex-wrap items-center gap-5 text-sm font-medium sm:gap-8">
            <router-link :to="dashboard || '/login'" class="inline-flex items-center gap-4 rounded-full bg-[#10594e] px-6 py-3.5 text-white transition-colors hover:bg-[#0a4138] dark:bg-[#97decb] dark:text-[#102523]">
              {{ dashboard ? t('home.goToDashboard') : t('home.getStarted') }}
              <Icon name="arrowRight" size="sm" />
            </router-link>
            <router-link :to="showModels ? '/model-plaza' : '/key-usage'" class="inline-flex items-center gap-2 hover:underline">
              <Icon :name="showModels ? 'grid' : 'chart'" size="sm" />
              {{ showModels ? t('nav.modelPlaza') : t('home.songdu.usage') }}
            </router-link>
          </div>
        </div>
      </section>
      <ul class="wrap grid gap-8 py-12 md:grid-cols-3">
        <li v-for="item in features" :key="item.icon" class="flex gap-4">
          <Icon :name="item.icon" size="lg" class="mt-0.5 shrink-0 text-[#147061] dark:text-[#97decb]" />
          <div>
            <h2 class="mb-2 text-lg font-semibold">{{ t(item.title) }}</h2>
            <p class="text-sm leading-6 opacity-75">{{ t(item.description) }}</p>
          </div>
        </li>
      </ul>
    </main>
    <footer class="wrap flex flex-wrap items-center justify-between gap-3 border-t border-[#80958a]/25 py-5 text-xs">
      <span>© {{ new Date().getFullYear() }} {{ brandName }}</span>
      <div class="flex gap-5">
        <router-link v-if="showModels" to="/key-usage">{{ t('home.songdu.usage') }}</router-link>
        <a v-if="docs" :href="docs" target="_blank" rel="noopener noreferrer">{{ t('home.docs') }}</a>
        <a :href="github" target="_blank" rel="noopener noreferrer">Powered by Sub2API</a>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { brandName, brandSubtitle } from '@/brand'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'

defineProps<{
  logo: string
  subtitle: string
  docs: string
  showModels: boolean
  dashboard: string
  dark: boolean
  github: string
}>()
defineEmits<{ toggleTheme: [] }>()
const { t } = useI18n()
const features = [
  { icon: 'grid', title: 'home.songdu.models', description: 'home.songdu.modelsDesc' },
  { icon: 'key', title: 'home.songdu.keys', description: 'home.songdu.keysDesc' },
  { icon: 'chart', title: 'home.songdu.cost', description: 'home.songdu.costDesc' },
] as const
</script>

<style scoped>
.wrap { width: min(86%, 1220px); margin-inline: auto; }
.hero { min-height: clamp(490px, 39vw, 760px); background: #fbf1df; }
.landscape {
  background: linear-gradient(90deg, #faf5eacc, transparent 65%), url('/songdu.webp') center / cover;
}
h1 {
  font-family: 'Songti SC', 'Noto Serif CJK SC', Georgia, serif;
  font-size: clamp(4rem, 7vw, 7.5rem);
  line-height: 1.1;
}
.dark .hero { background: #102523; }
.dark .landscape {
  background-image: linear-gradient(90deg, #102523 5%, #102523e6 35%, #10252338 80%), url('/songdu.webp');
}
@media (max-width: 767px) {
  .wrap { width: 90%; }
  .hero { padding-bottom: 62vw; }
  .hero .wrap { padding-block: 2.5rem 2rem; }
  h1 { font-size: clamp(3rem, 15vw, 4.5rem); }
  .landscape {
    top: auto;
    height: 63vw;
    background-position: right bottom;
    background-image: linear-gradient(#fbf1df, transparent 32%), url('/songdu.webp');
  }
  .dark .landscape {
    background-image: linear-gradient(#102523, #10252333 40%), url('/songdu.webp');
  }
}
</style>
