<script setup>
import { onActivated, ref } from 'vue'
const pane = ref(null)
const top = ref(0)
onActivated(() => { pane.value.scrollTop = top.value })
</script>

<template>
  <div ref="pane" class="min-w-0 flex-1 overflow-x-hidden overflow-y-auto px-4 md:px-8 pt-2 md:pt-8 pb-4"
    @scroll="top = $event.target.scrollTop">
    <div class="min-w-0 max-w-7xl mx-auto w-full">
      <slot />
    </div>
  </div>
</template>
