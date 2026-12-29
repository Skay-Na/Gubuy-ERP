<script setup>
import { ref } from 'vue'
import { List, ChatDotRound, ShoppingCart, Box, TrendCharts } from '@element-plus/icons-vue'
import request from '../utils/request'
import FollowupPanel from './FollowupPanel.vue'

const props = defineProps({ employeeId: { type: Number, required: true }, pendingCount: Number })
const emit = defineEmits(['checkout', 'inventory', 'orders'])

const followupsVisible = ref(false)
const todoVisible = ref(false)
const performanceVisible = ref(false)
const performance = ref(null)
const performanceFailed = ref(false)
async function showPerformance() {
  performanceVisible.value = true
  performance.value = null
  performanceFailed.value = false
  try {
    performance.value = (await request.get('/api/employees/' + props.employeeId + '/stats')).result
  } catch {
    performanceFailed.value = true
  }
}

function showTodoOrders(type) {
  todoVisible.value = false
  emit('orders', type)
}

function openPanel(key) {
  if (key === 'todo') todoVisible.value = true
  if (key === 'followups') followupsVisible.value = true
  if (key === 'performance') showPerformance()
}
defineExpose({ openPanel })
</script>

<template>
  <nav class="work-nav" aria-label="员工工作台">
    <button @click="todoVisible = true"><el-icon size="23"><List /></el-icon>今日待办</button>
    <button @click="followupsVisible = true"><el-icon size="23"><ChatDotRound /></el-icon>客户跟进</button>
    <button @click="emit('checkout')"><el-icon size="23"><ShoppingCart /></el-icon>销售开单</button>
    <button @click="emit('inventory')"><el-icon size="23"><Box /></el-icon>库存盘点</button>
    <button @click="showPerformance"><el-icon size="23"><TrendCharts /></el-icon>个人业绩</button>
  </nav>
  <el-drawer v-model="todoVisible" title="今日待办" size="min(100%, 420px)">
    <div class="todo-list">
      <el-button @click="todoVisible = false; followupsVisible = true">客户跟进</el-button>
      <el-button @click="todoVisible = false; emit('inventory')">盘点任务</el-button>
      <el-button @click="showTodoOrders('payment')">未收尾款 {{ pendingCount ?? '—' }} 笔</el-button>
      <el-button @click="showTodoOrders('pending_delivery')">待配送</el-button>
      <el-button @click="showTodoOrders('pending_install')">待安装</el-button>
    </div>
  </el-drawer>
  <el-drawer v-model="followupsVisible" class="staff-followups" title="客户跟进" size="min(100%, 520px)" destroy-on-close>
    <FollowupPanel staff />
  </el-drawer>
  <el-drawer v-model="performanceVisible" title="今日个人业绩" size="min(100%, 420px)">
    <el-button v-if="performanceFailed" @click="showPerformance">加载失败 · 重试</el-button>
    <p v-else-if="!performance">正在加载…</p>
    <template v-else>
      <p>今日成交 {{ performance.order_count }} 单</p>
      <p>商品销售额（折前）¥{{ performance.total_sales.toFixed(2) }}</p>
      <p>预计提成 ¥{{ performance.estimated_comm.toFixed(2) }}</p>
    </template>
  </el-drawer>

</template>

<style scoped>
.todo-list { display: grid; gap: 10px; padding: 14px; }
.todo-list button { margin: 0; min-height: 44px; }
:global(.staff-followups .el-drawer__header) { padding: 12px 16px !important; }
:global(.staff-followups .el-drawer__body) { padding: 12px 16px max(24px, env(safe-area-inset-bottom)) !important; }
:global(.staff-followups .el-drawer__close-btn) { width: 44px; height: 44px; }
.work-nav {
  position: fixed; bottom: 0; left: 0; width: 100%; z-index: 40;
  display: grid; grid-template-columns: repeat(5, minmax(0, 1fr));
  background: white; padding-bottom: env(safe-area-inset-bottom);
  box-shadow: 0 -1px 0 #ece9f7;
}
.work-nav button {
  display: flex; flex-direction: column; align-items: center; justify-content: center;
  gap: 4px; height: 68px; font-size: clamp(13px, 3.8vw, 15px); font-weight: 600;
  color: #443087; border: 0; background: #f6f6fc; touch-action: manipulation;
}
.work-nav button:nth-child(3) { color: #fff; background: #6248c8; }
.work-nav button:active { background: #e9e4ff; color: #443087; }
@media (max-width: 767px) { .work-nav { display: none; } }
</style>
