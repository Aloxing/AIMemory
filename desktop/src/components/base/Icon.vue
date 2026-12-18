<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(defineProps<{ name: string; size?: number | string; strokeWidth?: number }>(), {
  size: 16,
  strokeWidth: 1.5,
})

const ICONS: Record<string, string> = {
  dashboard: '<rect x="2.5" y="2.5" width="4.5" height="4.5" rx="1"/><rect x="9" y="2.5" width="4.5" height="4.5" rx="1"/><rect x="2.5" y="9" width="4.5" height="4.5" rx="1"/><rect x="9" y="9" width="4.5" height="4.5" rx="1"/>',
  inbox: '<path d="M2.5 9.2h3.1l1 1.7h4.8l1-1.7h2.1V13h-12z"/><path d="M4 3h8l1 6H3z"/>',
  folder: '<path d="M2.5 4.5h3.8l1.3 1.6h6V13h-11z"/>',
  cpu: '<rect x="4.5" y="4.5" width="7" height="7" rx="1.2"/><path d="M6.5 2v2M9.5 2v2M6.5 12v2M9.5 12v2M2 6.5h2M2 9.5h2M12 6.5h2M12 9.5h2"/><rect x="6.7" y="6.7" width="2.6" height="2.6" rx=".5"/>',
  braces: '<path d="M6 2.5c-1.6 0-2.1.9-2.1 2.1v1.2c0 .9-.6 1.5-1.5 1.7.9.2 1.5.8 1.5 1.7v1.2c0 1.2.5 2.1 2.1 2.1M10 2.5c1.6 0 2.1.9 2.1 2.1v1.2c0 .9.6 1.5 1.5 1.7-.9.2-1.5.8-1.5 1.7v1.2c0 1.2-.5 2.1-2.1 2.1"/>',
  message: '<path d="M2.5 3.5h11v7.2H8.2L5 13.3v-2.6H2.5z"/><path d="M5 6.2h6M5 8.2h3.5"/>',
  play: '<path d="M5 3.2 12.4 8 5 12.8z"/>',
  brain: '<path d="M8 2.8c-1.9 0-2.9 1.3-2.9 2.8-.9.4-1.4 1.2-1.4 2.1 0 .9.5 1.7 1.4 2.1 0 1.5 1.1 2.6 2.9 2.6z"/><path d="M8 2.8c1.9 0 2.9 1.3 2.9 2.8.9.4 1.4 1.2 1.4 2.1 0 .9-.5 1.7-1.4 2.1 0 1.5-1.1 2.6-2.9 2.6z"/><path d="M8 2.8v9.6M6 6.4c.8 0 1.2.5 1.2 1.2M10 6.4c-.8 0-1.2.5-1.2 1.2M6 9.4c.7 0 1.2-.4 1.2-1M10 9.4c-.7 0-1.2-.4-1.2-1"/>',
  wrench: '<path d="M10.4 2.3a3.4 3.4 0 0 0-3 4.8l-4.7 4.7a1.25 1.25 0 1 0 1.8 1.8l4.7-4.7a3.4 3.4 0 0 0 4.8-3l-2.2 2.1-1.7-.4-.4-1.7z"/>',
  book: '<path d="M2.8 3.3h4.1c.7 0 1.1.5 1.1 1.1v8c0-.6-.4-1-1.1-1H2.8z"/><path d="M13.2 3.3H9.1C8.4 3.3 8 3.8 8 4.4v8c0-.6.4-1 1.1-1h4.1z"/>',
  layers: '<path d="M8 2.3 13.6 5.4 8 8.5 2.4 5.4z"/><path d="M2.4 8.5 8 11.6l5.6-3.1M2.4 11.2 8 14.3l5.6-3.1"/>',
  key: '<circle cx="10.5" cy="5.2" r="2.6"/><path d="M8.6 7.1 2.8 13l1 1 1.2-1.2 1 1 1.2-1.2-1-1 1.1-1.1 1 1 1.2-1.2-1-1 1.2-1.2"/>',
  // Settings uses a distinct cog outline (derived from Lucide's ISC icon) so
  // it cannot be mistaken for the sun/moon theme switch.
  settings: '<g transform="scale(0.666667)" stroke-width="2.25"><path d="M9.671 4.136a2.34 2.34 0 0 1 4.659 0 2.34 2.34 0 0 0 3.319 1.915 2.34 2.34 0 0 1 2.33 4.033 2.34 2.34 0 0 0 0 3.831 2.34 2.34 0 0 1-2.33 4.033 2.34 2.34 0 0 0-3.319 1.915 2.34 2.34 0 0 1-4.659 0 2.34 2.34 0 0 0-3.32-1.915 2.34 2.34 0 0 1-2.33-4.033 2.34 2.34 0 0 0 0-3.831A2.34 2.34 0 0 1 6.35 6.051a2.34 2.34 0 0 0 3.319-1.915"/><circle cx="12" cy="12" r="3"/></g>',
  search: '<circle cx="7.1" cy="7.1" r="4.2"/><path d="m10.3 10.3 3.2 3.2"/>',
  plus: '<path d="M8 3v10M3 8h10"/>',
  minus: '<path d="M3 8h10"/>',
  trash: '<path d="M3.5 4.5h9M6 4.5V3h4v1.5M4.7 4.5l.6 8h5.4l.6-8M6.7 6.8v3.7M9.3 6.8v3.7"/>',
  edit: '<path d="M9.8 3.2 12.8 6.2 6.4 12.6 3 13l.4-3.4zM8.8 4.2l3 3"/>',
  copy: '<rect x="5.5" y="5.5" width="8" height="8" rx="1"/><path d="M3.5 10.5H3a.5.5 0 0 1-.5-.5V3a.5.5 0 0 1 .5-.5h7a.5.5 0 0 1 .5.5v.5"/>',
  download: '<path d="M8 2.5v8M4.8 7.4 8 10.6l3.2-3.2M3 13.5h10"/>',
  upload: '<path d="M8 13.5v-8M4.8 8.1 8 4.9l3.2 3.2M3 2.5h10"/>',
  x: '<path d="m3.5 3.5 9 9M12.5 3.5l-9 9"/>',
  refresh: '<path d="M13 6.2A5.2 5.2 0 1 0 13.1 10M13 2.7v3.5h-3.5"/>',
  check: '<path d="m2.8 8.4 3.2 3.1 7-7"/>',
  alert: '<path d="M8 2.4 14 13H2z"/><path d="M8 6.2v3.5M8 11.4h.01"/>',
  info: '<circle cx="8" cy="8" r="5.7"/><path d="M8 7.2v3.6M8 5.1h.01"/>',
  external: '<path d="M9 2.5h4.5V7M13.2 2.8 7 9M6 3.5H3.2v9.3h9.3V10"/>',
  'panel-left': '<rect x="2.3" y="2.8" width="11.4" height="10.4" rx="1.3"/><path d="M6.3 2.8v10.4"/>',
  'panel-right': '<rect x="2.3" y="2.8" width="11.4" height="10.4" rx="1.3"/><path d="M9.7 2.8v10.4"/>',
  sun: '<circle cx="8" cy="8" r="2.6"/><path d="M8 1.8v1.5M8 12.7v1.5M1.8 8h1.5M12.7 8h1.5M3.6 3.6l1.1 1.1M11.3 11.3l1.1 1.1M12.4 3.6l-1.1 1.1M4.7 11.3l-1.1 1.1"/>',
  moon: '<path d="M13 9.8A5.5 5.5 0 0 1 6.2 3a5.5 5.5 0 1 0 6.8 6.8z"/>',
  monitor: '<rect x="2" y="3" width="12" height="8.2" rx="1.2"/><path d="M5.2 13.5h5.6M8 11.2v2.3"/>',
  'chevron-right': '<path d="m6 3.2 4.8 4.8L6 12.8"/>',
  'chevron-left': '<path d="M10 3.2 5.2 8 10 12.8"/>',
  'chevron-down': '<path d="m3.2 6 4.8 4.8L12.8 6"/>',
  'chevron-up': '<path d="m3.2 10 4.8-4.8L12.8 10"/>',
  'chevrons-left': '<path d="m7.4 3.2-4.6 4.8 4.6 4.8M12.4 3.2 7.8 8l4.6 4.8"/>',
  'chevrons-right': '<path d="M8.6 3.2 13.2 8l-4.6 4.8M3.6 3.2 8.2 8l-4.6 4.8"/>',
  calendar: '<rect x="2.3" y="3.2" width="11.4" height="10.3" rx="1.5"/><path d="M5.2 2v2.6M10.8 2v2.6M2.3 6.5h11.4"/>',
  clock: '<circle cx="8" cy="8" r="5.7"/><path d="M8 4.5V8l2.3 1.5"/>',
  filter: '<path d="M2.4 3h11.2l-4.2 5v4.8l-2.8 1V8z"/>',
  save: '<path d="M2.8 2.8h8.9l1.5 1.5v8.9h-11.4z"/><path d="M5 2.8v3.5h5V2.8M5 13v-4h6v4"/>',
  shield: '<path d="M8 2 13 4v3.6c0 3-2 5.4-5 6.4-3-1-5-3.4-5-6.4V4z"/><path d="m5.8 7.8 1.6 1.6 2.8-3"/>',
  link: '<path d="M6.7 9.3a2.8 2.8 0 0 0 4 0l1.7-1.7a2.8 2.8 0 0 0-4-4l-.8.8M9.3 6.7a2.8 2.8 0 0 0-4 0L3.6 8.4a2.8 2.8 0 0 0 4 4l.8-.8"/>',
  terminal: '<rect x="2.2" y="2.8" width="11.6" height="10.4" rx="1.4"/><path d="m5 6 2.2 2L5 10M8.5 10.2h2.8"/>',
  database: '<ellipse cx="8" cy="4" rx="5" ry="2"/><path d="M3 4v4c0 1.1 2.2 2 5 2s5-.9 5-2V4M3 8v4c0 1.1 2.2 2 5 2s5-.9 5-2V8"/>',
  file: '<path d="M4 2.5h5l3 3v8H4z"/><path d="M9 2.5v3h3M6 8h4M6 10.5h4"/>',
  'arrow-left': '<path d="M13 8H3M7 4 3 8l4 4"/>',
  'arrow-right': '<path d="M3 8h10M9 4l4 4-4 4"/>',
  branch: '<circle cx="4.5" cy="3.5" r="1.4"/><circle cx="4.5" cy="12.5" r="1.4"/><circle cx="11.5" cy="6" r="1.4"/><path d="M4.5 5v6M5.9 6.1c0-1.3 1.2-2.1 4.2-2.1"/>',
  more: '<circle cx="3.2" cy="8" r="1"/><circle cx="8" cy="8" r="1"/><circle cx="12.8" cy="8" r="1"/>',
  globe: '<circle cx="8" cy="8" r="5.7"/><path d="M2.5 8h11M8 2.3c1.5 1.5 2.3 3.5 2.3 5.7S9.5 12.2 8 13.7C6.5 12.2 5.7 10.2 5.7 8S6.5 3.8 8 2.3z"/>',
  sparkles: '<path d="M8 2.2 9.2 5.8 12.8 7 9.2 8.2 8 11.8 6.8 8.2 3.2 7l3.6-1.2z"/><path d="M12.2 10.8v2.4M11 12h2.4M3.6 2.2v1.6M2.8 3h1.6"/>',
  logout: '<path d="M6 2.8H3.3v10.4H6M9.5 5 12.5 8l-3 3M12.5 8h-7"/>',
  circle: '<circle cx="8" cy="8" r="5.4"/>',
  'dot-filled': '<circle cx="8" cy="8" r="4" fill="currentColor" stroke="none"/>',
  archive: '<rect x="2.2" y="3" width="11.6" height="3" rx=".7"/><path d="M3.2 6v6.8h9.6V6M6.3 8.6h3.4"/>',
  play2: '<circle cx="8" cy="8" r="5.7"/><path d="M6.6 5.4 10.8 8l-4.2 2.6z"/>',
  grid: '<path d="M3 3h4v4H3zM9 3h4v4H9zM3 9h4v4H3zM9 9h4v4H9z"/>',
  list: '<path d="M5.5 4h8M5.5 8h8M5.5 12h8M2.5 4h.01M2.5 8h.01M2.5 12h.01"/>',
  'bar-chart': '<path d="M3 13V9M6.5 13V5.5M10 13V2.5M13.5 13V7"/>',
  'chevrons-up-down': '<path d="m4.5 6 3.5-3.5L11.5 6M4.5 10 8 13.5 11.5 10"/>',
  'trend-up': '<path d="m2.5 11.5 3.9-3.9 2.3 2.3 4.8-5.1M10.5 4.8h3.1v3.1"/>',
  'trend-down': '<path d="m2.5 4.5 3.9 3.9 2.3-2.3 4.8 5.1M10.5 11.2h3.1V8.1"/>',
}

const inner = computed(() => ICONS[props.name] ?? ICONS.file)
const px = computed(() => (typeof props.size === 'number' ? `${props.size}px` : props.size))
</script>

<template>
  <svg
    class="icon"
    :data-icon="name"
    :width="px"
    :height="px"
    viewBox="0 0 16 16"
    fill="none"
    stroke="currentColor"
    :stroke-width="strokeWidth"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
    v-html="inner"
  />
</template>

<style scoped>
.icon {
  flex-shrink: 0;
  display: inline-block;
  vertical-align: middle;
}
</style>
