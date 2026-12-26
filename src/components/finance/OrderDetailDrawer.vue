<script setup>
import { reactive, watch } from 'vue'
import { useRouter } from 'vue-router'
import { fetchOrders, fetchLedgerOrder } from '../../api/orders'

const props = defineProps({
  visible: { type: Boolean, default: false },
  orderNo: { type: String, default: '' },
  orderId: { type: Number, default: 0 }
})

const emit = defineEmits(['update:visible', 'close'])
const router = useRouter()

const state = reactive({
  loading: false,
  order: null,
  error: ''
})

watch(
  () => [props.visible, props.orderNo, props.orderId],
  async ([visible, orderNo, orderId], _, onCleanup) => {
    let active = true
    onCleanup(() => { active = false })
    if (!visible || !orderNo) return
    state.loading = true
    state.order = null
    state.error = ''
    try {
      const res = orderId
        ? await fetchLedgerOrder(orderId, orderNo)
        : await fetchOrders({ order_no: orderNo, page: 1, page_size: 1 })
      if (!active) return
      const order = orderId ? res.data?.data : res.data?.data?.[0]
      if (order?.order_no === orderNo && (!orderId || order.id === orderId)) state.order = order
      else state.error = '没有对应订单'
    } catch (error) {
      if (!active) return
      const status = error.response?.status
      state.error = status === 403 ? '无权查看此订单' : status === 404 ? '关联订单不可用' : '加载订单详情失败，请稍后重试'
    } finally {
      if (active) state.loading = false
    }
  },
  { immediate: true }
)

function close() {
  emit('update:visible', false)
  emit('close')
}

function jumpToOrderPage() {
  const no = state.order?.order_no || props.orderNo
  close()
  router.push({ path: '/admin/orders', query: { keyword: no } })
}

function formatCurrency(value) {
  return `¥${Number(value || 0).toLocaleString('zh-CN', {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2
  })}`
}

function formatDate(value) {
  return value
    ? new Date(value).toLocaleString('zh-CN', {
        year: 'numeric',
        month: '2-digit',
        day: '2-digit',
        hour: '2-digit',
        minute: '2-digit'
      })
    : '-'
}

function paymentLabel(method) {
  return ({ 1: '支付宝', 2: '微信', 3: '公户', 4: '混合支付', 5: '现金' })[method] || '其他'
}

function orderStatusLabel(status) {
  return ({ 1: '正常成交', 2: '已取消' })[status] || `状态 ${status}`
}
</script>

<template>
  <el-drawer
    :model-value="visible"
    :title="`订单详情 · ${orderNo}`"
    size="min(540px, 95vw)"
    append-to-body
    @update:model-value="close"
  >
    <div v-loading="state.loading" class="order-detail-body">
      <template v-if="state.order">
        <div class="order-detail-head">
          <div>
            <h3>{{ state.order.customer_name || '散客' }}</h3>
            <p>{{ state.order.customer_phone || '无电话' }} · {{ state.order.customer_address || '无地址' }}</p>
          </div>
          <el-tag :type="state.order.order_status === 1 ? 'success' : 'info'" effect="plain">
            {{ orderStatusLabel(state.order.order_status) }}
          </el-tag>
        </div>

        <div class="order-kv-grid">
          <div><span>订单总额</span><b>{{ formatCurrency(state.order.total_amount) }}</b></div>
          <div><span>客户应付</span><b>{{ formatCurrency(state.order.actual_pay_amount) }}</b></div>
          <div><span>收款状态</span><b>{{ state.order.payment_status === 2 ? '已结清' : '仅付定金' }}</b></div>
          <div><span>定金</span><b>{{ formatCurrency(state.order.deposit_amount) }}</b></div>
          <div v-if="state.order.order_status === 1 && state.order.payment_status === 1"><span>待收尾款</span><b>{{ formatCurrency(Math.max(0, state.order.actual_pay_amount - state.order.deposit_amount)) }}</b></div>
          <div><span>配送</span><b>{{ state.order.is_delivered ? '已配送' : '待配送' }}</b></div>
          <div><span>安装</span><b>{{ state.order.is_installed ? '已安装' : '待安装' }}</b></div>
          <div><span>国补资料</span><b>{{ ['无国补', '待提交', '已提交', '已回款'][state.order.subsidy_status] || '待核实' }}</b></div>
          <div><span>国补金额</span><b>{{ formatCurrency(state.order.subsidy_amount) }}</b></div>
          <div><span>支付方式</span><b>{{ paymentLabel(state.order.payment_method) }}</b></div>
          <div><span>开单员工</span><b>{{ state.order.employee?.name || '-' }}</b></div>
          <div><span>开单时间</span><b>{{ formatDate(state.order.created_at) }}</b></div>
          <div v-if="state.order.referral_fee > 0">
            <span>渠道奖励</span>
            <b>{{ formatCurrency(state.order.referral_fee) }}（{{ state.order.is_referral_fee_paid ? '已付' : '未付' }}）</b>
          </div>
          <div v-if="state.order.installation_fee > 0"><span>安装费用</span><b>{{ formatCurrency(state.order.installation_fee) }}</b></div>
          <div v-if="state.order.delivery_fee > 0"><span>配送费用</span><b>{{ formatCurrency(state.order.delivery_fee) }}</b></div>
          <div v-if="state.order.commission_amount > 0"><span>业务提成</span><b>{{ formatCurrency(state.order.commission_amount) }}</b></div>
        </div>

        <div v-if="state.order.remark" class="order-remark">备注：{{ state.order.remark }}</div>

        <el-table :data="state.order.order_items || []" size="small" border class="order-items-table">
          <el-table-column label="商品" min-width="160">
            <template #default="{ row: item }">{{ item.product?.name || `商品#${item.product_id}` }}</template>
          </el-table-column>
          <el-table-column prop="quantity" label="数量" width="60" align="center" />
          <el-table-column label="单价" width="95" align="right">
            <template #default="{ row: item }">{{ formatCurrency(item.unit_price) }}</template>
          </el-table-column>
          <el-table-column label="小计" width="100" align="right">
            <template #default="{ row: item }"><b>{{ formatCurrency((item.unit_price || 0) * (item.quantity || 0)) }}</b></template>
          </el-table-column>
        </el-table>

        <div class="order-drawer-actions">
          <el-button type="primary" plain @click="jumpToOrderPage">前往订单页查看完整记录</el-button>
        </div>
      </template>
      <el-empty v-else-if="!state.loading" :description="state.error || '暂无订单详情'" :image-size="64" />
    </div>
  </el-drawer>
</template>

<style scoped>
.order-detail-body { display: grid; gap: 14px; }
.order-detail-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; padding-bottom: 10px; border-bottom: 1px solid #eef1f7; }
.order-detail-head h3 { margin: 0 0 4px; font-size: 18px; color: #0f172a; }
.order-detail-head p { margin: 0; color: #64748b; font-size: 12.5px; }
.order-kv-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; padding: 12px; border-radius: 12px; background: #f8fafc; }
.order-kv-grid > div { display: grid; gap: 2px; }
.order-kv-grid span { color: #94a3b8; font-size: 11px; }
.order-kv-grid b { color: #0f172a; font-size: 13px; }
.order-remark { padding: 9px 12px; border-radius: 10px; background: #fffbeb; color: #92400e; font-size: 12px; }
.order-items-table { width: 100%; }
.order-drawer-actions { display: flex; justify-content: flex-end; }
</style>
