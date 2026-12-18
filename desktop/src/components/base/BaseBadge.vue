<script setup lang="ts">
withDefaults(
  defineProps<{
    tone?: 'muted' | 'accent' | 'success' | 'warning' | 'danger' | 'purple' | 'info'
    mono?: boolean
    dot?: boolean
  }>(),
  { tone: 'muted', mono: false, dot: false },
)
</script>

<template>
  <span class="chip" :class="[tone !== 'muted' ? `chip--${tone}` : 'chip--muted', { 'chip--mono': mono }]">
    <span v-if="dot" class="dot" :class="`dot--${tone === 'muted' ? 'accent' : tone}`" style="width: 5px; height: 5px" />
    <slot />
  </span>
</template>
