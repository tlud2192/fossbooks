<script setup>
import NavIcon from './NavIcon.vue'

defineProps({
  title: { type: String, required: true },
  subtitle: { type: String, default: '' },
  icon: { type: String, default: '' },
})
</script>

<template>
  <section class="qbd-window">
    <header class="window-titlebar">
      <span v-if="icon" class="title-icon"><NavIcon :name="icon" :size="15" /></span>
      <span>{{ title }}</span>
      <span v-if="subtitle" class="subtitle">— {{ subtitle }}</span>
      <span class="spacer"></span>
    </header>
    <div v-if="$slots.toolbar" class="window-toolbar"><slot name="toolbar" /></div>
    <div class="window-body"><slot /></div>
  </section>
</template>
