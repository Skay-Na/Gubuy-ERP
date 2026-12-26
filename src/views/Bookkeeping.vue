<script setup>
import PeriodSelect from '../components/PeriodSelect.vue'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { Plus, Refresh } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import BookkeepingEntryForm from '../components/bookkeeping/BookkeepingEntryForm.vue'
import BookkeepingLedger from '../components/bookkeeping/BookkeepingLedger.vue'
import BookkeepingSummary from '../components/bookkeeping/BookkeepingSummary.vue'
import { useBookkeeping } from '../composables/useBookkeeping'
import { downloadExcel } from '../utils/export'

const route = useRoute()
const period = ref('month')
const customStart = ref('')
const customEnd = ref('')
const customDateRange = computed(() => (customStart.value && customEnd.value ? [customStart.value, customEnd.value] : []))
const entryDrawerOpen = ref(false)
const submitting = ref(false)
const resetToken = ref(0)
const isMobile = ref(typeof window !== 'undefined' ? window.innerWidth <= 768 : false)
const ledgerFilters = ref(defaultLedgerFilters())

const {
  summary,
  entries,
  total,
  logSummary,
  categories,
  loading,
  ledgerLoading,
  accounts,
  fundAccounts,
  netAmount,
  totalBalance,
  loadSummary,
  loadEntries,
  createEntry,
  reverseEntry,
  refresh
} = useBookkeeping()

const periodOptions = [
  { label: '上月', value: 'last_month' },
  { label: '本年', value: 'year' },
  { label: '全部', value: 'all' }
]

const periodLabel = computed(() => ({
  today: '今日',
  '7d': '近7天',
  month: '本月',
  last_month: '上月',
  year: '本年',
  all: '累计',
  custom: '所选期间'
})[period.value] || '本期')

function updateViewport() {
  isMobile.value = window.innerWidth <= 768
}

function formatDate(date) {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

function defaultLedgerFilters() {
  const now = new Date()
  const firstDay = new Date(now.getFullYear(), now.getMonth(), 1)
  return {
    account_id: route.query.account_id ? Number(route.query.account_id) || route.query.account_id : '',
    start_date: formatDate(firstDay),
    end_date: formatDate(now),
    page: 1,
    page_size: 20
  }
}

function periodRange(value) {
  const now = new Date()
  if (value === 'all') return { start_date: undefined, end_date: undefined }
  if (value === 'custom') {
    return {
      start_date: customStart.value || undefined,
      end_date: customEnd.value || undefined
    }
  }
  if (value === 'last_month') {
    const start = new Date(now.getFullYear(), now.getMonth() - 1, 1)
    const end = new Date(now.getFullYear(), now.getMonth(), 0)
    return { start_date: formatDate(start), end_date: formatDate(end) }
  }
  if (value === '7d') {
    const start = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 6)
    return { start_date: formatDate(start), end_date: formatDate(now) }
  }
  let start = new Date(now.getFullYear(), now.getMonth(), now.getDate())
  if (value === 'month') start = new Date(now.getFullYear(), now.getMonth(), 1)
  if (value === 'year') start = new Date(now.getFullYear(), 0, 1)
  return { start_date: formatDate(start), end_date: formatDate(now) }
}

function periodFilters(value) {
  const baseFilters = {
    ...ledgerFilters.value,
    account_id: ledgerFilters.value.account_id || '',
    flow_type: ledgerFilters.value.flow_type || '',
    category: ledgerFilters.value.category || '',
    source_type: ledgerFilters.value.source_type || '',
    keyword: ledgerFilters.value.keyword || '',
    page: 1,
    page_size: ledgerFilters.value.page_size || 20
  }
  delete baseFilters.start_date
  delete baseFilters.end_date
  const range = periodRange(value)
  if (range.start_date) baseFilters.start_date = range.start_date
  if (range.end_date) baseFilters.end_date = range.end_date
  return baseFilters
}

function summaryQueryArgs() {
  if (period.value === '7d' || period.value === 'last_month' || period.value === 'custom') {
    const range = periodRange(period.value)
    return {
      period: 'custom',
      customRange: [range.start_date, range.end_date]
    }
  }
  return {
    period: period.value,
    customRange: customDateRange.value
  }
}

function selectPeriod(value) {
  period.value = value
  changePeriod()
}

function applyRange(start, end) {
  customStart.value = start
  customEnd.value = end
  selectPeriod('custom')
}

async function changePeriod() {
  if (period.value === 'custom' && customDateRange.value.length !== 2) return
  if (period.value === 'custom' && customStart.value > customEnd.value) {
    ElMessage.warning('开始日期不能晚于结束日期')
    return
  }
  ledgerFilters.value = periodFilters(period.value)
  const summaryArgs = summaryQueryArgs()
  try {
    await refresh({
      ...summaryArgs,
      filters: ledgerFilters.value
    })
  } catch {
    ElMessage.error('记账数据加载失败，请稍后重试')
  }
}

async function saveEntry({ payload, keepOpen }) {
  submitting.value = true
  try {
    await createEntry(payload)
    resetToken.value += 1
    if (!keepOpen) {
      entryDrawerOpen.value = false
    }
    ElMessage.success(payload.entry_type === 1 ? '收入已入账' : '支出已入账')
    await refresh({
      ...summaryQueryArgs(),
      filters: ledgerFilters.value
    })
  } catch (error) {
    ElMessage.error(error.response?.data?.msg || error.message || '记账失败')
  } finally {
    submitting.value = false
  }
}

async function handleReverse({ row, reason }) {
  try {
    await reverseEntry(row.id, reason)
    ElMessage.success(`已冲销「${row.category}」并回滚账户余额`)
    await refresh({
      ...summaryQueryArgs(),
      filters: ledgerFilters.value
    })
  } catch (error) {
    ElMessage.error(error.response?.data?.msg || error.message || '冲销失败')
  }
}

async function searchLedger(filters) {
  ledgerFilters.value = filters
  try {
    await loadEntries(filters)
  } catch {
    ElMessage.error('账目加载失败，请稍后重试')
  }
}

function exportLedger(filters) {
  downloadExcel('/api/finance/logs/export', filters)
}

async function reload() {
  const summaryArgs = summaryQueryArgs()
  try {
    await Promise.all([
      loadSummary(summaryArgs.period, summaryArgs.customRange),
      loadEntries(ledgerFilters.value)
    ])
  } catch {
    ElMessage.error('刷新失败，请稍后重试')
  }
}

onMounted(() => {
  window.addEventListener('resize', updateViewport)
  changePeriod()
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', updateViewport)
})
</script>

<template>
  <main class="bookkeeping-page">
    <header class="page-header">
      <div>
        <div class="page-kicker">BOOKKEEPING</div>
        <h1>专业记账</h1>
        <p>
          以流水对账为主视图，点「记一笔」即可快速录账；工程专项开销请到「<router-link to="/admin/engineering/expenses">工程开销</router-link>」。
        </p>
      </div>
      <div class="header-actions">
        <el-button type="primary" :icon="Plus" @click="entryDrawerOpen = true">记一笔</el-button>
        <el-button @click="$router.push('/admin/ai-import?kind=expense')">拍照记账</el-button>
        <el-button :icon="Refresh" :loading="loading || ledgerLoading" @click="reload">刷新</el-button>
      </div>
    </header>

    <section class="period-bar">
      <div class="period-pills" role="group" aria-label="统计期间">
        <button
          v-for="opt in periodOptions"
          :key="opt.value"
          type="button"
          class="period-pill"
          :class="{ active: period === opt.value }"
          @click="selectPeriod(opt.value)"
        >
          {{ opt.label }}
        </button>
      </div>
      <PeriodSelect :start="ledgerFilters.start_date" :end="ledgerFilters.end_date" @apply="applyRange" />
    </section>

    <BookkeepingSummary
      :summary="summary"
      :net-amount="netAmount"
      :total-balance="totalBalance"
      :fund-account-count="fundAccounts.length"
      :period-label="periodLabel"
      :loading="loading"
    />

    <BookkeepingLedger
      :accounts="accounts"
      :categories="categories"
      :rows="entries"
      :total="total"
      :log-summary="logSummary"
      :loading="ledgerLoading"
      :initial-filters="ledgerFilters"
      @search="searchLedger"
      @export="exportLedger"
      @reverse="handleReverse"
    />

    <button type="button" class="mobile-add-button" @click="entryDrawerOpen = true">
      <el-icon><Plus /></el-icon><span>记一笔</span>
    </button>

    <el-drawer
      v-model="entryDrawerOpen"
      :direction="isMobile ? 'btt' : 'rtl'"
      :size="isMobile ? '90%' : '500px'"
      :with-header="!isMobile"
      title="记一笔新账"
      class="bookkeeping-drawer"
      destroy-on-close
    >
      <div v-if="isMobile" class="mobile-entry-sheet">
        <div class="sheet-handle"></div>
        <div class="sheet-heading">
          <div><span>快速记账</span><h2>记一笔新账</h2></div>
          <button type="button" @click="entryDrawerOpen = false">关闭</button>
        </div>
        <BookkeepingEntryForm mobile :accounts="accounts" :submitting="submitting" :reset-token="resetToken" @submit="saveEntry" />
      </div>
      <div v-else class="desktop-entry-drawer">
        <BookkeepingEntryForm :accounts="accounts" :submitting="submitting" :reset-token="resetToken" @submit="saveEntry" />
      </div>
    </el-drawer>
  </main>
</template>

<style scoped>
.bookkeeping-page { display: grid; width: 100%; max-width: 1320px; min-width: 0; min-height: 100%; margin: 0 auto; padding: 24px 28px; gap: 16px; overflow-x: clip; box-sizing: border-box; background: #f6f9fc; align-content: start; }
.page-header { display: flex; align-items: center; justify-content: space-between; gap: 20px; }
.page-kicker { color: #635bff; font-size: 11px; font-weight: 800; letter-spacing: .15em; }
.page-header h1 { margin: 4px 0; color: #0f172a; font-size: 27px; letter-spacing: -.04em; }
.page-header p { margin: 0; color: #64748b; font-size: 12.5px; }
.page-header p a { color: #635bff; font-weight: 700; text-decoration: none; }
.page-header p a:hover { text-decoration: underline; }
.header-actions { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.period-bar { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 10px; padding: 8px 12px; border: 1px solid #e2e8f0; border-radius: 14px; background: #fff; }
.period-pills { display: flex; align-items: center; flex-wrap: wrap; gap: 6px; }
.period-pill { padding: 6px 13px; border: 1px solid transparent; border-radius: 999px; background: #f1f5f9; color: #475569; font-size: 12.5px; font-weight: 700; cursor: pointer; transition: all .15s; }
.period-pill:hover { background: #e8e9ff; color: #4b44c8; }
.period-pill.active { background: #635bff; color: #fff; box-shadow: 0 4px 12px rgba(99, 91, 255, .24); }
.custom-period { display: flex; align-items: center; gap: 8px; color: #64748b; font-size: 12px; }
.custom-period input[type="date"] { padding: 5px 10px; border: 1px solid #cbd5e1; border-radius: 8px; background: #f8fafc; color: #0f172a; font-size: 12.5px; font-family: inherit; }
.custom-period input[type="date"]:focus { outline: none; border-color: #635bff; background: #fff; }
.desktop-entry-drawer { padding: 4px 4px 16px; }
.mobile-add-button { display: none; }
.mobile-entry-sheet { padding: 8px 16px max(16px, env(safe-area-inset-bottom)); }
.sheet-handle { width: 42px; height: 5px; margin: 0 auto 12px; border-radius: 999px; background: #cbd5e1; }
.sheet-heading { display: flex; align-items: center; justify-content: space-between; margin-bottom: 14px; }
.sheet-heading span { color: #635bff; font-size: 10px; font-weight: 900; letter-spacing: .1em; }
.sheet-heading h2 { margin: 2px 0 0; color: #0f172a; font-size: 19px; }
.sheet-heading button { border: 0; background: transparent; color: #64748b; font-size: 13px; }
@media (max-width: 768px) {
  .bookkeeping-page { padding: 15px 12px 92px; gap: 12px; }
  .page-header { flex-direction: column; align-items: flex-start; gap: 10px; }
  .page-header h1 { font-size: 23px; }
  .header-actions { width: 100%; }
  .header-actions :deep(.el-button) { margin-left: 0; }
  .period-bar { padding: 8px 10px; }
  .custom-period { width: 100%; justify-content: flex-start; }
  .custom-period input[type="date"] { flex: 1; min-width: 0; }
  .mobile-add-button { position: fixed; right: 18px; bottom: max(20px, env(safe-area-inset-bottom)); z-index: 40; display: inline-flex; min-height: 50px; align-items: center; gap: 7px; padding: 0 20px; border: 0; border-radius: 999px; color: #fff; background: #635bff; font-size: 14px; font-weight: 800; box-shadow: 0 12px 26px rgba(99, 91, 255, .36); }
}
</style>

<style>
@media (max-width: 768px) {
  .bookkeeping-drawer { width: 100% !important; max-width: 100vw; border-radius: 20px 20px 0 0; overflow: hidden; }
  .bookkeeping-drawer .el-drawer__body { min-width: 0; padding: 0; overflow-x: hidden; }
}
</style>
