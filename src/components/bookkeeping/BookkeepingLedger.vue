<script setup>
import { reactive, watch } from 'vue'
import { Download, Search, View } from '@element-plus/icons-vue'
import { ElMessageBox } from 'element-plus'
import OrderDetailDrawer from '../finance/OrderDetailDrawer.vue'

const props = defineProps({
  accounts: { type: Array, default: () => [] },
  categories: { type: Array, default: () => [] },
  rows: { type: Array, default: () => [] },
  total: { type: Number, default: 0 },
  logSummary: {
    type: Object,
    default: () => ({ income: 0, expense: 0, net: 0, count: 0 })
  },
  loading: Boolean,
  initialFilters: { type: Object, default: () => ({}) }
})

const emit = defineEmits(['search', 'export', 'reverse'])
const filters = reactive({
  account_id: '',
  flow_type: '',
  category: '',
  source_type: '',
  keyword: '',
  start_date: '',
  end_date: '',
  page: 1,
  page_size: 20
})

let keywordTimer = null

const orderDrawer = reactive({
  visible: false,
  orderId: 0,
  orderNo: ''
})

watch(
  () => props.initialFilters,
  (value) => {
    if (!value) return
    filters.account_id = value.account_id ? Number(value.account_id) || value.account_id : ''
    filters.flow_type = value.flow_type || ''
    filters.category = value.category || ''
    filters.source_type = value.source_type || ''
    filters.keyword = value.keyword || ''
    filters.start_date = value.start_date || ''
    filters.end_date = value.end_date || ''
    filters.page = Number(value.page) > 0 ? Number(value.page) : 1
    filters.page_size = Number(value.page_size) > 0 ? Number(value.page_size) : 20
  },
  { immediate: true, deep: true }
)

function onKeywordInput() {
  clearTimeout(keywordTimer)
  keywordTimer = setTimeout(() => submit(), 320)
}

function toQuery() {
  return {
    account_id: filters.account_id || undefined,
    flow_type: filters.flow_type || undefined,
    category: filters.category || undefined,
    source_type: filters.source_type || undefined,
    keyword: filters.keyword.trim() || undefined,
    start_date: filters.start_date || undefined,
    end_date: filters.end_date || undefined,
    page: filters.page,
    page_size: filters.page_size
  }
}

function submit() {
  filters.page = 1
  emit('search', toQuery())
}

function reset() {
  Object.assign(filters, {
    account_id: '',
    flow_type: '',
    category: '',
    source_type: '',
    keyword: '',
    page: 1
  })
  emit('search', toQuery())
}

function changePage(page) {
  filters.page = page
  emit('search', toQuery())
}

function changePageSize(size) {
  filters.page_size = size
  filters.page = 1
  emit('search', toQuery())
}

function hasOrderTrace(row) {
  return Boolean(row?.related_order?.id && row.related_order.order_no)
}

function openOrderDetail(row) {
  if (!hasOrderTrace(row)) return
  orderDrawer.orderId = row.related_order.id
  orderDrawer.orderNo = row.related_order.order_no
  orderDrawer.visible = true
}

async function handleReverse(row) {
  const orderHint = row.related_order
    ? `\n关联订单 ${row.related_order.order_no}（${row.related_order.customer_name || '散客'}）对应的费用/奖励字段将同步回滚。`
    : ''
  try {
    const { value } = await ElMessageBox.prompt(
      `确认冲销「${row.category}」${flowName(row.flow_type)} ${formatCurrency(row.amount)}（账户：${row.account?.name || '-'}）？${orderHint}\n\n冲销将生成一条配对红冲流水并回滚账户余额（可选填冲销原因）：`,
      '冲销手工流水',
      {
        confirmButtonText: '确认冲销',
        cancelButtonText: '取消',
        inputPlaceholder: '可选，例如：金额录错 / 选错账户',
        confirmButtonClass: 'el-button--danger'
      }
    )
    emit('reverse', { row, reason: (value || '').trim() })
  } catch {
    // 用户取消
  }
}

function formatCurrency(value) {
  return `¥${Number(value || 0).toLocaleString('zh-CN', {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2
  })}`
}

function formatDate(value) {
  return value
    ? new Date(value).toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
    : '-'
}

function flowName(type) {
  return ({ 1: '收入', 2: '支出', 3: '调拨', 4: '校准' })[type] || '其他'
}

function flowTag(type) {
  return ({ 1: 'success', 2: 'danger', 3: 'warning', 4: 'info' })[type] || 'info'
}

function amountClass(type) {
  return type === 1 ? 'income' : type === 2 ? 'expense' : 'neutral'
}

function amountPrefix(type) {
  return type === 1 ? '+' : type === 2 ? '-' : ''
}

function canReverse(row) {
  return row.source_type === 'manual' && !row.reversal_pair_id && (row.flow_type === 1 || row.flow_type === 2)
}

function paymentLabel(method) {
  return ({ 1: '支付宝', 2: '微信', 3: '公户', 4: '混合支付', 5: '现金' })[method] || '其他'
}

function orderStatusLabel(status) {
  return ({ 1: '正常成交', 2: '已取消' })[status] || `状态 ${status}`
}
</script>

<template>
  <section class="ledger-card">
    <div class="ledger-heading">
      <div>
        <span>账目明细</span>
        <h2>流水台账与对账核查</h2>
      </div>
      <el-button plain :icon="Download" @click="emit('export', toQuery())">导出明细</el-button>
    </div>

    <div class="ledger-filters">
      <el-select v-model="filters.flow_type" clearable placeholder="全部收支" @change="submit">
        <el-option label="收入" :value="1" />
        <el-option label="支出" :value="2" />
        <el-option label="内部调拨" :value="3" />
        <el-option label="余额校准" :value="4" />
      </el-select>
      <el-select v-model="filters.account_id" clearable placeholder="全部账户" @change="submit">
        <el-option v-for="account in accounts" :key="account.id" :label="account.name" :value="account.id" />
      </el-select>
      <el-select v-model="filters.category" filterable clearable placeholder="全部分类" @change="submit">
        <el-option v-for="cat in categories" :key="cat" :label="cat" :value="cat" />
      </el-select>
      <el-select v-model="filters.source_type" clearable placeholder="全部来源" @change="submit">
        <el-option label="手工记账" value="manual" />
        <el-option label="业务自动" value="system" />
      </el-select>
      <el-input v-model="filters.keyword" clearable placeholder="搜索往来客户、单号、备注" @input="onKeywordInput" @keyup.enter="submit">
        <template #prefix><el-icon><Search /></el-icon></template>
      </el-input>
      <el-button text @click="reset">重置</el-button>
    </div>

    <div class="filter-summary-bar">
      <span class="summary-count">筛选结果共 <b>{{ logSummary.count || total }}</b> 笔</span>
      <span class="summary-sep">·</span>
      <span>有效收入 <b class="income">+{{ formatCurrency(logSummary.income) }}</b></span>
      <span>有效支出 <b class="expense">-{{ formatCurrency(logSummary.expense) }}</b></span>
      <span>净额 <b :class="Number(logSummary.net || 0) >= 0 ? 'income' : 'expense'">{{ formatCurrency(logSummary.net) }}</b></span>
      <small>（已自动剔除成对冲销流水）</small>
    </div>

    <el-table :data="rows" v-loading="loading" class="desktop-ledger" empty-text="没有符合条件的账目">
      <el-table-column label="时间" width="118">
        <template #default="{ row }">{{ formatDate(row.created_at) }}</template>
      </el-table-column>
      <el-table-column label="收支" width="76" align="center">
        <template #default="{ row }">
          <el-tag :type="flowTag(row.flow_type)" effect="plain" size="small">{{ flowName(row.flow_type) }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="分类" min-width="115">
        <template #default="{ row }">
          <span>{{ row.category }}</span>
          <el-tag v-if="row.reversal_pair_id && row.category !== '手工冲销'" size="small" type="info" effect="plain" class="reversed-tag">已冲销</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="金额" width="138" align="right">
        <template #default="{ row }">
          <button
            v-if="hasOrderTrace(row)"
            type="button"
            class="amount-trace-btn"
            :class="[amountClass(row.flow_type), { 'is-reversed': row.reversal_pair_id }]"
            title="点击追溯关联订单详情"
            @click="openOrderDetail(row)"
          >
            {{ amountPrefix(row.flow_type) }}{{ formatCurrency(row.amount) }}
          </button>
          <b v-else :class="[amountClass(row.flow_type), { 'is-reversed': row.reversal_pair_id }]">
            {{ amountPrefix(row.flow_type) }}{{ formatCurrency(row.amount) }}
          </b>
        </template>
      </el-table-column>
      <el-table-column label="账户 / 余额" min-width="140">
        <template #default="{ row }">
          <div class="stacked-cell">
            <b>{{ row.account?.name || '-' }}</b>
            <small>余 {{ formatCurrency(row.balance_after) }}</small>
          </div>
        </template>
      </el-table-column>
      <el-table-column label="关联订单 / 往来备注" min-width="230">
        <template #default="{ row }">
          <div class="stacked-cell">
            <template v-if="row.related_order">
              <div class="order-link-line">
                <button type="button" class="order-link-btn" @click="openOrderDetail(row)">
                  <el-icon><View /></el-icon>
                  <span>{{ row.related_order.customer_name || '散客' }} · {{ row.related_order.items_summary || row.related_no }}</span>
                </button>
              </div>
              <small>单号 {{ row.related_order.order_no }} · 实付 {{ formatCurrency(row.related_order.actual_pay_amount) }}<template v-if="row.remark"> · {{ row.remark }}</template></small>
            </template>
            <template v-else>
              <span>{{ row.counterparty || row.remark || '-' }}</span>
              <small v-if="row.related_no || (row.counterparty && row.remark)">
                {{ [row.related_no, row.counterparty ? row.remark : ''].filter(Boolean).join(' · ') }}
              </small>
            </template>
          </div>
        </template>
      </el-table-column>
      <el-table-column label="来源" width="76" align="center">
        <template #default="{ row }">
          <span class="source-pill" :class="row.source_type === 'manual' ? 'manual' : ''">{{ row.source_type === 'manual' ? '手工' : '自动' }}</span>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="90" align="center" fixed="right">
        <template #default="{ row }">
          <el-button v-if="canReverse(row)" link type="danger" size="small" @click="handleReverse(row)">冲销</el-button>
          <span v-else-if="row.reversal_pair_id" class="muted-op">已配对</span>
          <span v-else class="muted-op">—</span>
        </template>
      </el-table-column>
    </el-table>

    <div v-loading="loading" class="mobile-ledger">
      <article v-for="row in rows" :key="row.id" class="ledger-item">
        <div class="ledger-item-top">
          <div>
            <el-tag :type="flowTag(row.flow_type)" effect="plain" size="small">{{ flowName(row.flow_type) }}</el-tag>
            <span class="source-pill" :class="row.source_type === 'manual' ? 'manual' : ''">{{ row.source_type === 'manual' ? '手工' : '自动' }}</span>
            <el-tag v-if="row.reversal_pair_id && row.category !== '手工冲销'" size="small" type="info" effect="plain">已冲销</el-tag>
          </div>
          <button
            v-if="hasOrderTrace(row)"
            type="button"
            class="amount-trace-btn mobile-trace-amount"
            :class="[amountClass(row.flow_type), { 'is-reversed': row.reversal_pair_id }]"
            @click="openOrderDetail(row)"
          >
            {{ amountPrefix(row.flow_type) }}{{ formatCurrency(row.amount) }}
          </button>
          <strong v-else :class="[amountClass(row.flow_type), { 'is-reversed': row.reversal_pair_id }]">
            {{ amountPrefix(row.flow_type) }}{{ formatCurrency(row.amount) }}
          </strong>
        </div>
        <div class="ledger-item-title">
          <b>{{ row.category }}</b>
          <span>{{ row.account?.name || '未关联账户' }}</span>
        </div>
        <div v-if="row.related_order" class="mobile-order-box" @click="openOrderDetail(row)">
          <b>{{ row.related_order.customer_name || '散客' }} · {{ row.related_order.items_summary || row.related_no }}</b>
          <small>单号 {{ row.related_order.order_no }} · 实付 {{ formatCurrency(row.related_order.actual_pay_amount) }}（点击看订单）</small>
        </div>
        <p v-else-if="row.counterparty || row.remark">{{ row.counterparty ? `往来：${row.counterparty}` : row.remark }}</p>
        <div class="ledger-item-meta">
          <span>{{ formatDate(row.created_at) }}</span>
          <span>余额 {{ formatCurrency(row.balance_after) }}</span>
          <el-button v-if="canReverse(row)" link type="danger" size="small" class="mobile-rev-btn" @click="handleReverse(row)">冲销</el-button>
        </div>
      </article>
      <el-empty v-if="!loading && !rows.length" description="没有符合条件的账目" :image-size="64" />
    </div>

    <div class="ledger-footer">
      <span>共 {{ total }} 条记录</span>
      <el-pagination
        v-if="total > 0"
        background
        layout="sizes, prev, pager, next"
        :current-page="filters.page"
        :page-size="filters.page_size"
        :page-sizes="[20, 50, 100]"
        :total="total"
        @current-change="changePage"
        @size-change="changePageSize"
      />
    </div>

    <OrderDetailDrawer v-model:visible="orderDrawer.visible" :order-id="orderDrawer.orderId" :order-no="orderDrawer.orderNo" />
  </section>
</template>

<style scoped>
.ledger-card { width: 100%; min-width: 0; padding: 20px; border: 1px solid #e2e8f0; border-radius: 18px; box-sizing: border-box; background: #fff; }
.ledger-heading { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.ledger-heading span { color: #635bff; font-size: 11px; font-weight: 800; letter-spacing: .12em; }
.ledger-heading h2 { margin: 2px 0 0; color: #0f172a; font-size: 18px; }
.ledger-filters { display: grid; grid-template-columns: 108px 128px 140px 108px minmax(200px, 1fr) auto; gap: 8px; margin: 16px 0 10px; }
.filter-summary-bar { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 14px; padding: 9px 14px; margin-bottom: 14px; border: 1px solid #eef1f7; border-radius: 11px; background: #fafbfe; color: #475569; font-size: 12.5px; }
.filter-summary-bar small { color: #94a3b8; font-size: 11px; margin-left: auto; }
.summary-sep { color: #cbd5e1; }
.desktop-ledger { width: 100%; }
.mobile-ledger { display: none; }
.stacked-cell { display: grid; gap: 2px; }
.stacked-cell b, .stacked-cell span { color: #334155; font-size: 13px; }
.stacked-cell small { color: #94a3b8; font-size: 11px; }
.order-link-btn { display: inline-flex; align-items: center; gap: 5px; padding: 0; border: 0; background: transparent; color: #4b44c8; font-size: 12.5px; font-weight: 700; cursor: pointer; text-align: left; }
.order-link-btn:hover { text-decoration: underline; }
.amount-trace-btn { padding: 0; border: 0; border-bottom: 1px dashed currentColor; background: transparent; font-weight: 800; font-size: inherit; font-variant-numeric: tabular-nums; cursor: pointer; }
.amount-trace-btn:hover { opacity: .82; border-bottom-style: solid; }
.mobile-trace-amount { font-size: 16px; }
.reversed-tag { margin-left: 6px; }
.is-reversed { text-decoration: line-through; opacity: .55; }
.income { color: #059669; }
.expense { color: #e11d48; }
.neutral { color: #475569; }
.source-pill { display: inline-flex; padding: 2px 7px; border-radius: 999px; color: #64748b; background: #f1f5f9; font-size: 11px; font-weight: 700; }
.source-pill.manual { color: #4b44c8; background: #e8e9ff; }
.muted-op { color: #cbd5e1; font-size: 12px; }
.ledger-footer { display: flex; align-items: center; justify-content: space-between; margin-top: 16px; color: #94a3b8; font-size: 12px; flex-wrap: wrap; gap: 10px; }

@media (max-width: 1180px) {
  .ledger-filters { grid-template-columns: repeat(3, minmax(0, 1fr)); }
}
@media (max-width: 720px) {
  .ledger-card { padding: 14px; border-radius: 16px; }
  .ledger-filters { grid-template-columns: repeat(2, minmax(0, 1fr)); margin: 12px 0; }
  .ledger-filters > :nth-child(5) { grid-column: 1 / -1; width: 100%; }
  .filter-summary-bar small { margin-left: 0; }
  .desktop-ledger { display: none; }
  .mobile-ledger { display: grid; gap: 10px; }
  .ledger-item { padding: 13px; border: 1px solid #e2e8f0; border-radius: 14px; background: #fff; }
  .ledger-item-top, .ledger-item-title, .ledger-item-meta { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
  .ledger-item-top > div { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
  .ledger-item-top strong { font-size: 16px; }
  .ledger-item-title { margin-top: 10px; color: #334155; }
  .ledger-item-title span { color: #64748b; font-size: 11.5px; }
  .mobile-order-box { display: grid; gap: 2px; margin: 8px 0; padding: 8px 10px; border-radius: 9px; background: #eef0ff; color: #4b44c8; cursor: pointer; }
  .mobile-order-box b { font-size: 12.5px; }
  .mobile-order-box small { font-size: 11px; opacity: .85; }
  .ledger-item p { margin: 8px 0; color: #64748b; font-size: 12px; overflow-wrap: anywhere; }
  .ledger-item-meta { justify-content: flex-start; flex-wrap: wrap; color: #94a3b8; font-size: 11px; margin-top: 6px; }
  .mobile-rev-btn { margin-left: auto; }
  .ledger-footer { flex-direction: column; align-items: flex-start; }
}
</style>
