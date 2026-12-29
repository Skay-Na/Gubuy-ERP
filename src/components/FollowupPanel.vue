<script setup>
import { computed, onMounted, ref } from 'vue'
import dayjs from 'dayjs'
import { ElMessage } from 'element-plus'
import request from '../utils/request'
import { fetchOrders } from '../api/orders'
import FollowupForm from './FollowupForm.vue'

const props = defineProps({ staff: Boolean })
const data = ref(null)
const busy = ref(false)
const error = ref('')
const group = ref('今日')
const preview = ref(false)
const selected = ref(0)
const orders = ref([])
const groups = ['今日', '逾期', '未来', '待核实', '已结束']
const file = computed(() => data.value?.files.find(item => item.id === selected.value))
const contacts = item => item.events.filter(event => event.kind === '联系')
const owner = id => data.value.team?.find(person => person.id === id)?.name || (id ? '员工 ' + id : '待分配')
function bucket(item) {
  if (item.stage === '待核实' || (!item.owner_id && item.due)) return '待核实'
  if (!item.due) return '已结束'
  return item.due < data.value.today ? '逾期' : item.due === data.value.today ? '今日' : '未来'
}
const grouped = computed(() => Object.fromEntries(groups.map(key => [key, data.value?.files.filter(item => bucket(item) === key) || []])))

async function load() {
  error.value = ''
  data.value = null
  try {
    const result = (await request.get('/api/followups')).result
    if (!Array.isArray(result?.files) || !result.today) throw new Error('跟进列表数据异常')
    data.value = result
    if (props.staff && !grouped.value[group.value].length) {
      group.value = groups.find(key => grouped.value[key].length) || '今日'
    }
  } catch {
    error.value = '客户跟进加载失败'
  }
}

async function select(item) {
  selected.value = item.id
  orders.value = []
  if (!props.staff || !item.due) return
  try {
    const result = await fetchOrders({ order_status: '1', keyword: item.phone, fields: 'light' })
    const sources = item.events.map(event => event.source_order_id).filter(Boolean)
    orders.value = result.result.filter(order => order.id > sources[0] && !sources.includes(order.id) && order.customer_name === item.customer_name && order.customer_phone === item.phone)
  } catch {
    ElMessage.error('后续订单加载失败')
  }
}

async function save(payload) {
  if (busy.value) return
  busy.value = true
  try {
    if (payload.first_days) await request.put('/api/followup-rule', payload)
    else await request.post('/api/followups/' + selected.value, payload)
    ElMessage.success('已保存')
    await load()
  } catch (err) {
    ElMessage.error(err.response?.data?.msg || '保存失败')
  } finally {
    busy.value = false
  }
}
onMounted(load)
</script>

<template>
  <section class="cases" :class="{ staff }">
    <h2 v-if="!staff">装修客户跟进</h2>
    <el-button v-if="error" @click="load">{{ error }} · 重试</el-button>
    <p v-else-if="!data">正在加载…</p>
    <template v-else-if="preview">
      <el-button @click="preview = false">返回客户列表</el-button>
      <FollowupForm preview :today="data.today" />
    </template>
    <template v-else-if="!file">
      <div v-if="staff" class="staff-guide">
        <strong v-if="!data.files.length">暂时没有分配给你的装修客户</strong>
        <p v-if="!data.files.length">开单时购买中央空调、风管机或壁挂炉，系统会按商品分类为开单员工建立跟进档案。历史订单需另行核对。</p>
        <p v-else>共 {{ data.files.length }} 位客户，点客户姓名填写跟进记录。</p>
        <button @click="preview = true">查看跟进模板和填写示例</button>
        <button @click="load">刷新</button>
      </div>
      <div class="groups">
        <button v-for="key in groups" :key="key" :aria-pressed="group === key" @click="group = key">{{ key }} {{ grouped[key].length }}</button>
      </div>
      <p v-if="!grouped[group].length && (!staff || data.files.length)">暂无{{ group }}客户</p>
      <button v-for="item in grouped[group]" :key="item.id" class="customer" @click="select(item)">
        <b>{{ item.customer_name || '散客' }} · {{ owner(item.owner_id) }} · {{ contacts(item).length }} 次联系</b>
        <span>{{ item.stage }} · {{ item.due || '结束' }} <strong v-if="group === '逾期'">逾期 {{ dayjs(data.today).diff(item.due, 'day') }} 天</strong></span>
        <span>{{ contacts(item).at(-1)?.progress || '装修进度待了解' }} · {{ contacts(item).at(-1)?.need || '需求待了解' }}</span>
        <span>{{ contacts(item).at(-1)?.note || '尚无沟通记录' }}</span>
        <span>下一步 {{ contacts(item).at(-1)?.plan || '待安排' }}</span>
      </button>
      <details v-if="!staff">
        <summary>新客户提醒设置</summary>
        <label>首次（成交后天数）<el-input-number v-model="data.rule.first_days" :min="1" :max="364" /></label>
        <label>再次（成交后天数）<el-input-number v-model="data.rule.second_days" :min="2" :max="365" /></label>
        <el-button :loading="busy" @click="save(data.rule)">保存设置</el-button>
      </details>
    </template>
    <template v-else>
      <el-button @click="selected = 0">返回客户</el-button>
      <h3>{{ file.customer_name }} · {{ file.phone }} · {{ file.stage }}</h3>
      <p>负责人 {{ owner(file.owner_id) }} · 下次 {{ file.due || '待核实' }}<span v-if="file.second_due"> · 第二次提醒 {{ file.second_due }}</span></p>
      <label v-if="!staff">负责人交接
        <el-select :model-value="file.owner_id" :disabled="busy" @change="id => save({ revision: file.revision, owner_id: id })">
          <el-option v-for="person in data.team" :key="person.id" :label="person.name" :value="person.id" />
        </el-select>
      </label>
      <FollowupForm v-if="staff && file.due" :key="file.revision" :file="file" :today="data.today" :busy="busy" :orders="orders" @save="save" />
      <h3>联系时间线 · {{ contacts(file).length }} 次登记</h3>
      <article v-for="event in file.events" :key="event.id">
        <b>{{ dayjs(event.created_at).format('YYYY-MM-DD HH:mm') }} · {{ event.kind }} · {{ owner(event.owner_id) }} {{ event.method }}</b>
        <p v-if="event.progress">{{ event.progress }} · {{ event.need }}</p>
        <p>{{ event.note }}</p>
        <p>{{ event.stage }} {{ event.plan }} {{ event.due }}</p>
        <router-link v-if="!staff && event.order_no" :to="{ path: '/admin/orders', query: { order_no: event.order_no } }">{{ event.order_no }}</router-link>
        <span v-else>{{ event.order_no }}</span>
      </article>
    </template>
  </section>
</template>

<style scoped>
.cases { display: grid; gap: 12px; overflow-wrap: anywhere; color: #343250; }
h2, h3 { font-weight: 700; font-size: 18px; }
.groups { display: flex; gap: 6px; flex-wrap: wrap; }
button, article { border-radius: 14px; border: 0; padding: 12px; min-height: 44px; background: #f6f6fc; }
button[aria-pressed=true] { background: #e9e4ff; color: #443087; }
.customer { display: grid; gap: 5px; text-align: left; }
strong { color: #a33723; }
.staff-guide { background: #f1edff; border-radius: 14px; padding: 14px; line-height: 1.65; }
.staff-guide strong { color: #443087; }
.staff-guide button { margin: 10px 6px 0 0; background: white; color: #443087; font-weight: 600; }
.staff .groups { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); }
.staff .groups button { padding: 8px 4px; font-size: 14px; }
.staff .customer { padding: 16px; line-height: 1.6; }
label, summary { display: block; padding: 10px 0; }
</style>
