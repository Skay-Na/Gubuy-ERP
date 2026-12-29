<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { House, Box, ShoppingCart, Tickets, MoreFilled, User } from '@element-plus/icons-vue'

const props = defineProps({ staff: Boolean })
const emit = defineEmits(['select'])
const route = useRoute()
const admin = [
  ['dashboard', '首页', House], ['products', '商品', Box],
  ['pos', '收银', ShoppingCart], ['orders', '订单', Tickets], ['more', '更多', MoreFilled]
]
const employee = [
  ['terminal', '收银', ShoppingCart], ['orders', '订单', Tickets],
  ['inventory', '库管', Box], ['profile', '我的', User]
]
const active = computed(() => props.staff
  ? (route.name === 'StaffInventory' ? 'inventory' : 'terminal')
  : admin.find(([id]) => id === route.path.split('/')[2])?.[0] || 'more')
</script>

<template>
  <nav class="mobile-tabs" :aria-label="staff ? '员工导航' : '管理导航'">
    <button v-for="[id, title, icon] in staff ? employee : admin" :key="id" type="button"
      :aria-current="id === active ? 'page' : undefined" @click="emit('select', id)">
      <component :is="icon" aria-hidden="true" />
      <span>{{ title }}</span>
    </button>
  </nav>
</template>

<style scoped>
.mobile-tabs {
  display: flex;
  flex: none;
  background: #fff;
  box-shadow: 0 -1px 0 #e2e8f0;
  padding-bottom: env(safe-area-inset-bottom, 0px);
}
button {
  flex: 1;
  height: 56px;
  display: grid;
  justify-items: center;
  align-content: center;
  gap: 2px;
  font-size: 11px;
  font-weight: 600;
  color: #526174;
  touch-action: manipulation;
}
svg { width: 22px; height: 22px; }
button[aria-current] { color: #5145cd; }
button:active { background: #eef2ff; }
@media (min-width: 768px) { .mobile-tabs { display: none; } }
</style>
