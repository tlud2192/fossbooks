<script setup>
import { onBeforeUnmount, watch } from 'vue'
import NavIcon from './NavIcon.vue'

const props = defineProps({
  title: { type: String, required: true },
  icon: { type: String, default: '' },
  open: { type: Boolean, default: false },
  wide: { type: Boolean, default: false },
})
const emit = defineEmits(['close'])

function onKeydown(e) {
  if (e.key === 'Escape' && props.open) emit('close')
}

watch(
  () => props.open,
  (open) => {
    if (open) window.addEventListener('keydown', onKeydown)
    else window.removeEventListener('keydown', onKeydown)
  },
)
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <div v-if="open" class="dialog-backdrop" @mousedown.self="emit('close')">
    <div class="dialog" :class="{ wide }" role="dialog" aria-modal="true" :aria-label="title">
      <header class="dialog-titlebar">
        <span v-if="icon" class="title-icon"><NavIcon :name="icon" :size="15" /></span>
        <span>{{ title }}</span>
        <span class="spacer"></span>
        <button class="dialog-close" type="button" aria-label="Close" @click="emit('close')">×</button>
      </header>
      <div class="dialog-body"><slot /></div>
      <footer class="dialog-footer"><slot name="footer" /></footer>
    </div>
  </div>
</template>
