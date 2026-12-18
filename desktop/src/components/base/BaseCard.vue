<script setup lang="ts">
withDefaults(defineProps<{ title?: string; subtitle?: string; padding?: 'none' | 'sm' | 'md'; flush?: boolean }>(), {
  padding: 'md',
  flush: false,
})
</script>

<template>
  <section class="panel card">
    <header v-if="title || $slots.header || $slots.actions" class="card__header">
      <slot name="header">
        <div class="card__titles">
          <h3 class="card__title">{{ title }}</h3>
          <p v-if="subtitle" class="card__subtitle">{{ subtitle }}</p>
        </div>
      </slot>
      <div v-if="$slots.actions" class="card__actions"><slot name="actions" /></div>
    </header>
    <div class="card__body" :class="[`card__body--${padding}`, { 'card__body--flush': flush }]">
      <slot />
    </div>
    <footer v-if="$slots.footer" class="card__footer"><slot name="footer" /></footer>
  </section>
</template>

<style scoped lang="scss">
.card {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.card__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 11px 14px;
  border-bottom: 1px solid var(--border-subtle);
  min-height: 44px;
}

.card__titles {
  min-width: 0;
}

.card__title {
  font-size: 12.5px;
  font-weight: 650;
  letter-spacing: 0.015em;
  color: var(--text-1);
}

.card__subtitle {
  margin-top: 2px;
  color: var(--text-3);
  font-size: 11.5px;
}

.card__actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.card__body {
  flex: 1;
  min-height: 0;
}

.card__body--none { padding: 0; }
.card__body--sm { padding: 10px; }
.card__body--md { padding: 14px; }
.card__body--flush { padding-bottom: 0; }

.card__footer {
  padding: 10px 14px;
  border-top: 1px solid var(--border-subtle);
  background: var(--surface-2);
  border-radius: 0 0 var(--radius-lg) var(--radius-lg);
}
</style>
