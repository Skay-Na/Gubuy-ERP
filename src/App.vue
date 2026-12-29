<script setup>
import { staffSession } from './router/staffTabs'
</script>

<template>
  <router-view v-slot="{ Component, route }">
    <KeepAlive v-if="['StaffTerminal', 'StaffInventory'].includes(route.name)" :key="staffSession">
      <component :is="Component" />
    </KeepAlive>
    <component v-else :is="Component" />
  </router-view>
</template>
