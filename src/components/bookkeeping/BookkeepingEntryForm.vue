<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ArrowDown, ArrowRight, Check, Link, Plus, Wallet } from '@element-plus/icons-vue'
import { useBookkeepingOrderSearch } from '../../composables/useBookkeepingOrderSearch'

const props = defineProps({
  accounts: { type: Array, default: () => [] },
  submitting: Boolean,
  resetToken: { type: Number, default: 0 },
  mobile: Boolean
})

const emit = defineEmits(['submit'])

const incomeCategories = ['销售外收入', '安装服务', '运费收入', '补贴返还', '利息收入', '其他收入']
const expenseCategories = ['日常采购', '渠道奖励', '员工提成', '安装费', '运输配送', '水电物业', '员工报销', '营销推广', '房租', '其他支出']
const orderLinkedCategories = {
  '渠道奖励': '订单渠道奖励',
  '员工提成': '订单员工提成',
  '安装费': '订单安装费',
  '运输配送': '订单送货费用'
}

const form = reactive({
  entry_type: 2,
  category: '日常采购',
  amount: '',
  account_id: null,
  order_id: null,
  counterparty: '',
  related_no: '',
  remark: '',
  occurred_at: ''
})

const showCustomCategory = ref(false)
const showExtraFields = ref(false)

const {
  orderOptions,
  orderSearchLoading,
  searchOrders,
  searchCustomers
} = useBookkeepingOrderSearch()

const categories = computed(() => (form.entry_type === 1 ? incomeCategories : expenseCategories))
const selectedAccount = computed(() => props.accounts.find(account => account.id === form.account_id))
const isChannelRewardCategory = computed(() => form.category.trim() === '渠道奖励')
const orderLinkRequired = computed(() => form.entry_type === 2 && isChannelRewardCategory.value)
const channelRewardRequiresExpense = computed(() => form.entry_type !== 2 && isChannelRewardCategory.value)
const isOrderScenario = computed(() => {
  const cat = form.category.trim()
  return Boolean(orderLinkedCategories[cat]) || cat.includes('退款')
})
const extraExpanded = computed(() =>
  showExtraFields.value || isOrderScenario.value || Boolean(form.order_id || form.counterparty || form.occurred_at)
)
const canSubmit = computed(() =>
  Boolean(
    form.account_id &&
    form.category.trim() &&
    Number(form.amount) > 0 &&
    (!orderLinkRequired.value || form.order_id) &&
    !channelRewardRequiresExpense.value &&
    !(form.entry_type === 2 && form.account_id === 3) &&
    !props.submitting
  )
)
const selectedOrder = computed(() => orderOptions.value.find(order => order.id === form.order_id))
const linkedOrderField = computed(() => orderLinkedCategories[form.category.trim()] || '')

watch(
  () => props.accounts,
  (accounts) => {
    if (!accounts.length || form.account_id) return
    form.account_id = accounts.find(account => account.is_default_expense)?.id || accounts[0].id
  },
  { immediate: true }
)

watch(
  () => form.entry_type,
  (type) => {
    form.category = type === 1 ? incomeCategories[0] : expenseCategories[0]
    showCustomCategory.value = false
    if (type === 2 && form.account_id === 3) {
      form.account_id = props.accounts.find(account => account.is_default_expense)?.id || props.accounts.find(account => account.id !== 3)?.id || null
    }
  }
)

watch(
  () => props.resetToken,
  () => {
    form.amount = ''
    form.order_id = null
    form.counterparty = ''
    form.related_no = ''
    form.remark = ''
    form.occurred_at = ''
  }
)

function pickCategory(category) {
  form.category = category
  showCustomCategory.value = false
}

function toggleCustomCategory() {
  showCustomCategory.value = !showCustomCategory.value
}

function selectOrder(orderID) {
  if (!orderID) {
    form.order_id = null
    form.related_no = ''
    return
  }
  const order = orderOptions.value.find(item => item.id === orderID)
  if (!order) return
  form.order_id = order.id
  form.related_no = order.order_no
  form.counterparty = order.customer_name || form.counterparty
}

function selectCustomer(suggestion) {
  form.counterparty = suggestion.value
}

function submit(keepOpen = false) {
  if (!canSubmit.value) return
  emit('submit', {
    keepOpen,
    payload: {
      entry_type: form.entry_type,
      category: form.category.trim(),
      amount: Number(form.amount),
      account_id: form.account_id,
      order_id: form.order_id || undefined,
      counterparty: form.counterparty.trim(),
      related_no: form.related_no.trim(),
      remark: form.remark.trim(),
      occurred_at: form.occurred_at || ''
    }
  })
}

onMounted(() => searchOrders(''))
</script>

<template>
  <section class="entry-form" :class="{ mobile }">
    <div class="entry-type-switch" role="group" aria-label="收支类型">
      <button type="button" :class="{ active: form.entry_type === 2, expense: form.entry_type === 2 }" @click="form.entry_type = 2">支出</button>
      <button type="button" :class="{ active: form.entry_type === 1, income: form.entry_type === 1 }" @click="form.entry_type = 1">收入</button>
    </div>

    <label class="amount-field">
      <span>{{ form.entry_type === 1 ? '收入金额' : '支出金额' }}</span>
      <div class="amount-control">
        <b>¥</b>
        <input v-model="form.amount" type="number" min="0.01" step="0.01" inputmode="decimal" placeholder="0.00" @keyup.enter="submit(false)" />
      </div>
    </label>

    <div class="category-field">
      <div class="category-head">
        <span class="field-label">分类</span>
        <button type="button" class="custom-toggle" @click="toggleCustomCategory">
          <el-icon><Plus /></el-icon>
          <span>{{ showCustomCategory ? '收起自定义' : '自定义分类' }}</span>
        </button>
      </div>
      <div class="category-list">
        <button v-for="category in categories" :key="category" type="button" :class="{ active: form.category === category }" @click="pickCategory(category)">
          {{ category }}
        </button>
      </div>
      <el-input v-if="showCustomCategory || !categories.includes(form.category)" v-model="form.category" maxlength="50" placeholder="输入自定义分类名称" class="custom-cat-input" />
    </div>

    <label class="form-field">
      <span>资金账户</span>
      <el-select v-model="form.account_id" placeholder="选择账户" class="full-width">
        <el-option
          v-for="account in accounts"
          :key="account.id"
          :label="`${account.name}${account.id === 3 && form.entry_type === 2 ? ' · 冻结不可支出' : ''}`"
          :value="account.id"
          :disabled="form.entry_type === 2 && account.id === 3"
        />
      </el-select>
      <small v-if="selectedAccount"><el-icon><Wallet /></el-icon> 当前余额 ¥{{ Number(selectedAccount.balance || 0).toFixed(2) }}</small>
    </label>

    <div class="extra-section">
      <button v-if="!isOrderScenario" type="button" class="extra-toggle" @click="showExtraFields = !showExtraFields">
        <el-icon><component :is="extraExpanded ? ArrowDown : ArrowRight" /></el-icon>
        <span>补充往来客户、关联订单或补录时间（选填）</span>
      </button>

      <div v-if="extraExpanded" class="extra-grid">
        <label class="form-field">
          <span>关联订单 <i>{{ orderLinkRequired ? '必填 · 渠道奖励须关联订单' : '选填 · 单号/客户/拼音' }}</i></span>
          <el-select
            v-model="form.order_id"
            filterable
            remote
            clearable
            remote-show-suffix
            :remote-method="searchOrders"
            :loading="orderSearchLoading"
            :placeholder="orderLinkRequired ? '搜索并选择本次奖励对应订单' : '选填，关联系统订单'"
            class="full-width"
            @visible-change="visible => visible && searchOrders('')"
            @change="selectOrder"
          >
            <el-option v-for="order in orderOptions" :key="order.id" :label="`${order.order_no} · ${order.customer_name || '散客'}`" :value="order.id">
              <div class="order-option">
                <div>
                  <b>{{ order.order_no }}</b>
                  <small>{{ order.customer_name || '散客' }} · {{ order.customer_phone || '无电话' }}{{ order.is_referral_fee_paid ? ' · 渠道奖励已支出' : '' }}</small>
                </div>
                <strong>¥{{ Number(order.actual_pay_amount || 0).toFixed(2) }}</strong>
              </div>
            </el-option>
          </el-select>
          <small v-if="selectedOrder">
            <el-icon><Link /></el-icon>
            已关联 {{ selectedOrder.order_no }} · 实付 ¥{{ Number(selectedOrder.actual_pay_amount || 0).toFixed(2) }}
            <template v-if="selectedOrder.is_referral_fee_paid"> · <b style="color:#e11d48">渠道奖励已支出（勿重复登记）</b></template>
            <template v-else-if="isChannelRewardCategory"> · 渠道奖励未支出</template>
          </small>
        </label>

        <label class="form-field">
          <span>往来客户 <i>选填</i></span>
          <el-autocomplete
            v-model="form.counterparty"
            :fetch-suggestions="searchCustomers"
            clearable
            maxlength="100"
            placeholder="搜索已有客户或直接输入"
            class="full-width"
            @select="selectCustomer"
          >
            <template #default="{ item }">
              <div class="customer-option"><b>{{ item.value }}</b><small>{{ item.phone || '无电话' }} · {{ item.orderNo }}</small></div>
            </template>
          </el-autocomplete>
        </label>

        <label class="form-field">
          <span>发生时间 <i>默认当前时间</i></span>
          <el-date-picker
            v-model="form.occurred_at"
            type="datetime"
            value-format="YYYY-MM-DD HH:mm:ss"
            format="YYYY-MM-DD HH:mm"
            placeholder="默认现在，可补录历史时间"
            clearable
            class="full-width"
          />
        </label>
      </div>
    </div>

    <div v-if="channelRewardRequiresExpense" class="order-link-hint">渠道奖励必须通过支出登记。</div>
    <div v-else-if="linkedOrderField" class="order-link-hint" :class="{ active: selectedOrder }">
      <el-icon><Link /></el-icon>
      <span v-if="isChannelRewardCategory && selectedOrder">保存后会把本笔支出记入 {{ selectedOrder.order_no }}，并标记渠道奖励已支出。</span>
      <span v-else-if="isChannelRewardCategory">选择对应订单后，系统会同步登记实际奖励金额和发放状态。</span>
      <span v-else-if="selectedOrder">保存后将同步增加 {{ selectedOrder.order_no }} 的{{ linkedOrderField }}。</span>
      <span v-else>选择关联订单后，这笔金额会同步增加到{{ linkedOrderField }}。</span>
    </div>

    <label class="form-field remark-field">
      <span>备注 <i>选填</i></span>
      <el-input v-model="form.remark" type="textarea" :rows="2" maxlength="255" show-word-limit placeholder="补充用途、经手情况或核对说明" />
    </label>

    <div class="submit-actions">
      <button type="button" class="submit-button secondary" :disabled="!canSubmit" @click="submit(true)">
        保存并继续
      </button>
      <button type="button" class="submit-button" :class="form.entry_type === 1 ? 'income' : 'expense'" :disabled="!canSubmit" @click="submit(false)">
        <el-icon><Check /></el-icon>
        {{ submitting ? '正在入账…' : `确认记${form.entry_type === 1 ? '收入' : '支出'}` }}
      </button>
    </div>
  </section>
</template>

<style scoped>
.entry-form { display: grid; width: 100%; min-width: 0; gap: 14px; }
.entry-type-switch { display: grid; grid-template-columns: repeat(2, 1fr); padding: 4px; border-radius: 12px; background: #f1f5f9; }
.entry-type-switch button { min-height: 38px; border: 0; border-radius: 9px; background: transparent; color: #64748b; font-size: 14px; font-weight: 800; cursor: pointer; transition: all .15s; }
.entry-type-switch button.active { background: #fff; box-shadow: 0 2px 8px rgba(15, 23, 42, .08); }
.entry-type-switch button.active.expense { color: #e11d48; }
.entry-type-switch button.active.income { color: #059669; }
.amount-field > span, .field-label, .form-field > span { display: block; margin-bottom: 6px; color: #475569; font-size: 12px; font-weight: 700; }
.form-field i { color: #94a3b8; font-size: 11px; font-style: normal; font-weight: 400; }
.amount-control { display: flex; align-items: baseline; gap: 8px; padding: 4px 0 8px; border-bottom: 2px solid #cbd5e1; }
.amount-control:focus-within { border-color: #635bff; }
.amount-control b { color: #64748b; font-size: 24px; }
.amount-control input { min-width: 0; width: 100%; border: 0; outline: 0; background: transparent; color: #0f172a; font-size: 34px; font-weight: 900; letter-spacing: -.03em; font-variant-numeric: tabular-nums; }
.amount-control input::-webkit-inner-spin-button { appearance: none; }
.category-field { min-width: 0; }
.category-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 6px; }
.category-head .field-label { margin-bottom: 0; }
.custom-toggle { display: inline-flex; align-items: center; gap: 4px; border: 0; background: transparent; color: #635bff; font-size: 12px; font-weight: 600; cursor: pointer; padding: 0; }
.category-list { display: flex; flex-wrap: wrap; gap: 7px; }
.category-list button { padding: 6px 11px; border: 1px solid #dbe3ee; border-radius: 999px; background: #fff; color: #475569; font-size: 12px; font-weight: 600; cursor: pointer; transition: all .12s; }
.category-list button.active { border-color: #635bff; color: #fff; background: #635bff; }
.custom-cat-input { margin-top: 8px; }
.form-field { min-width: 0; display: block; }
.full-width { width: 100%; }
.form-field small { display: flex; align-items: center; gap: 4px; margin-top: 5px; color: #64748b; font-size: 11px; flex-wrap: wrap; }
.extra-section { border: 1px solid #eef1f7; border-radius: 12px; padding: 10px 12px; background: #fafbfe; }
.extra-toggle { display: flex; width: 100%; align-items: center; gap: 6px; border: 0; background: transparent; color: #475569; font-size: 12px; font-weight: 600; cursor: pointer; padding: 0; text-align: left; }
.extra-grid { display: grid; gap: 11px; margin-top: 10px; }
.customer-option { display: grid; line-height: 1.35; }
.customer-option b { color: #334155; }
.customer-option small { color: #94a3b8; font-size: 11px; }
.order-option { display: flex; align-items: center; justify-content: space-between; gap: 16px; }
.order-option > div { display: grid; line-height: 1.35; }
.order-option b { color: #334155; }
.order-option small { color: #94a3b8; font-size: 11px; }
.order-option strong { color: #0f172a; font-size: 12px; }
.order-link-hint { display: flex; align-items: center; gap: 7px; padding: 9px 12px; border: 1px solid #fde68a; border-radius: 10px; color: #92400e; background: #fffbeb; font-size: 12px; }
.order-link-hint.active { border-color: #dcdaff; color: #4b44c8; background: #eef0ff; }
.submit-actions { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 10px; padding-top: 4px; }
.submit-button { display: inline-flex; min-height: 44px; align-items: center; justify-content: center; gap: 6px; padding: 0 16px; border: 0; border-radius: 11px; color: #fff; font-size: 14px; font-weight: 800; cursor: pointer; }
.submit-button.secondary { background: #eef0ff; color: #4b44c8; border: 1px solid #dcdaff; font-weight: 700; }
.submit-button.expense { background: #e11d48; box-shadow: 0 8px 18px rgba(225, 29, 72, .18); }
.submit-button.income { background: #059669; box-shadow: 0 8px 18px rgba(5, 150, 105, .18); }
.submit-button:disabled { cursor: not-allowed; opacity: .45; box-shadow: none; }
@media (max-width: 560px) {
  .amount-control input { font-size: 30px; }
  .category-list { flex-wrap: nowrap; padding: 0 2px 5px; overflow-x: auto; scrollbar-width: none; }
  .category-list::-webkit-scrollbar { display: none; }
  .category-list button { flex: 0 0 auto; }
  .submit-actions { grid-template-columns: 1fr; }
}
</style>
