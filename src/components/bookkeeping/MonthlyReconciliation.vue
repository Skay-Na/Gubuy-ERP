<script setup>
import { computed, ref, watch } from 'vue'
import dayjs from 'dayjs'
import { ElMessage } from 'element-plus'
import request from '../../utils/request'

const month = ref(dayjs().subtract(1, 'month').format('YYYY-MM'))
const data = ref(null)
const busy = ref(false)
const error = ref('')
const edit = ref(null)
const amount = ref(null)
const reason = ref('')
const progress = ref('待查证')
const difference = computed(() => amount.value == null ? null : Math.round(amount.value * 100) - Math.round(edit.value.log.amount * 100))
const money = cents => (cents / 100).toFixed(2)
const path = () => '/api/reconciliation?month=' + month.value

async function load() {
  const target = month.value
  data.value = null
  error.value = ''
  edit.value = null
  try {
    const res = await request.get(path())
    if (target === month.value) data.value = res.result
  } catch {
    if (target === month.value) error.value = '读取对账记录失败'
  }
}
function open(row) {
  edit.value = row
  amount.value = row.review ? row.review.handwritten / 100 : null
  reason.value = row.review?.reason || ''
  progress.value = row.review?.progress === '已核对' ? '待查证' : row.review?.progress || '待查证'
}
async function save(complete) {
  if (busy.value) return
  busy.value = true
  try {
    const payload = complete ? { complete } : {
      log_id: edit.value.log.id, handwritten: Math.round(amount.value * 100), reason: reason.value, progress: progress.value
    }
    await request.post(path(), { ...payload, digest: data.value.digest })
    await load()
    ElMessage.success('对账记录已保存')
  } catch (err) {
    ElMessage.error(err.response?.data?.msg || '保存失败')
  } finally {
    busy.value = false
  }
}
watch(month, load, { immediate: true })
</script>

<template>
  <section class="review">
    <header>
      <input type="month" v-model="month" aria-label="对账月份" :max="dayjs().format('YYYY-MM')" :disabled="busy">
      <template v-if="data">
        <b>{{ data.completed ? '月度已完成' : '已核对 ' + data.checked + ' / ' + data.rows.length }}</b>
        <el-button v-if="!data.completed" type="primary" :loading="busy"
          :disabled="!data.rows.length || data.checked !== data.rows.length || month >= dayjs().format('YYYY-MM')" @click="save(true)">完成月度核对</el-button>
      </template>
    </header>
    <el-button v-if="error" @click="load">{{ error }} · 重试</el-button>
    <p v-else-if="!data">正在加载…</p>
    <el-empty v-else-if="!data.rows.length" description="本月暂无流水" />
    <article v-for="row in data?.rows || []" :key="row.log.id">
      <div>{{ row.log.created_at.slice(0,10) }} · {{ row.log.category }} · {{ row.log.related_no || '无关联单号' }}</div>
      <div>ERP {{ row.log.amount.toFixed(2) }} · 手写 {{ row.review ? money(row.review.handwritten) : '待录入' }}</div>
      <div v-if="row.review">差额 {{ money(row.difference) }} · {{ row.review.progress }} {{ row.review.reason }}</div>
      <el-button v-if="!data.completed" @click="open(row)">核对</el-button>
    </article>
    <el-dialog :model-value="!!edit" title="逐笔核对" width="min(420px, 95vw)" @close="edit = null">
      <template v-if="edit">
        <p>ERP {{ edit.log.amount.toFixed(2) }} · 手写金额</p>
        <el-input-number v-model="amount" :precision="2" :min="0" :max="99999999.99" />
        <p v-if="difference !== null">差额 {{ money(difference) }}</p>
        <template v-if="difference">
          <el-input v-model="reason" placeholder="差异原因" maxlength="255" />
          <el-select v-model="progress" aria-label="处理进度">
            <el-option v-for="value in ['待查证','查证中','已说明']" :key="value" :label="value" :value="value" />
          </el-select>
        </template>
        <el-button type="primary" :loading="busy" :disabled="amount == null || (!!difference && !reason.trim())" @click="save(false)">保存核对</el-button>
      </template>
    </el-dialog>
  </section>
</template>

<style scoped>
.review, article { display: grid; gap: 12px; }
header { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; }
article { padding: 16px; border-radius: 16px; background: white; overflow-wrap: anywhere; }
input, button { min-height: 44px; }
article button { justify-self: start; }
</style>
