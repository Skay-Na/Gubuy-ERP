<script setup>
import { ref } from 'vue'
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
</script>

<template>
  <nav class="work-nav" aria-label="员工工作台">
    <button @click="todoVisible = true">今日待办</button>
    <button @click="followupsVisible = true">客户跟进</button>
    <button @click="emit('checkout')">销售开单</button>
    <button @click="emit('inventory')">库存盘点</button>
    <button @click="showPerformance">个人业绩</button>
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
  <el-drawer v-model="followupsVisible" title="客户跟进" size="min(100%, 520px)" destroy-on-close>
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
.el-drawer :deep(.cases) { padding: 12px; }
.work-nav { position: fixed; bottom: 0; left: 0; width: 100%; display: grid; grid-template-columns: repeat(5,minmax(0,1fr)); background: white; padding-bottom: env(safe-area-inset-bottom); z-index: 40; }
.work-nav button { min-height: 48px; font-size: 13px; font-weight: 600; color: #443087; border: 0; background: #f6f6fc; }
.work-nav button:active { background: #e9e4ff; }

</style>
