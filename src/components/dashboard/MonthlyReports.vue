<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import request from '../../utils/request'

const endpoint = '/api/monthly-reports'
const enabled = ref(false)
const visible = ref(false)
const loading = ref(false)
const rows = ref([])
const runTime = ref('')
const month = ref('')
const lastMonth = ref('')
const failed = computed(() => rows.value.filter(r => r.state === 'failed').length)
const unseen = computed(() => rows.value.filter(r => r.state === 'ready' && r.unread).length)
const newest = computed(() => new Set([...new Set(rows.value.map(r => r.month))].map(m => rows.value.find(r => r.month === m).id)))
const missing = computed(() => month.value && month.value <= lastMonth.value && !rows.value.some(r => r.month === month.value))
let poll
let active = false

async function load() {
  if (active) return
  active = true
  try {
    const { result } = await request.get(endpoint)
    enabled.value = !result.disabled
    if (!enabled.value) return
    rows.value = result.rows || []
    runTime.value = result.time
    lastMonth.value = result.last_month
    if (!month.value) month.value = result.last_month
  } catch {
    // The shared interceptor displays errors and handles expired sessions.
  } finally {
    active = false
  }
}
onMounted(async () => {
  poll = window.setInterval(() => {
    if (enabled.value && !loading.value && !document.hidden) load()
  }, 60000)
  await load()
})
onUnmounted(() => window.clearInterval(poll))

async function perform(action, row = {}) {
  if (loading.value) return
  if (action === 'confirm') {
    try {
      await ElMessageBox.confirm(
        '请确认已核对 ' + row.month + ' 的手写账、收退款、国补、工资和盘点。确认后归档正式月报，保留旧版，不修改原账或库存。若数据有变，将另存预结算版。',
        '已完成对账并同意归档？', { confirmButtonText: '已核对，确认归档', cancelButtonText: '继续核对', type: 'warning' }
      )
    } catch { return }
  }
  loading.value = true
  try {
    if (action === 'download') {
      const { data } = await request.get(endpoint + '/' + row.id, { responseType: 'blob', timeout: 120000 })
      if (!data.type.includes('spreadsheetml') || await data.slice(0, 2).text() !== 'PK') throw new Error('文件无效')
      const a = document.createElement('a')
      a.href = URL.createObjectURL(data)
      a.download = '美的智慧家_' + row.month + '_经营月报_' + (row.confirmed ? '正式版' : '预结算') + '_V' + row.version + '.xlsx'
      document.body.appendChild(a)
      a.click()
      a.remove()
      window.setTimeout(() => URL.revokeObjectURL(a.href), 60000)
    } else {
      const { msg } = await request.post(endpoint, {
        action, month: row.month || month.value, version: row.version || 0, reconciled: action === 'confirm'
      }, { timeout: 180000 })
      ElMessage.info(msg)
    }
  } catch {
    if (action === 'download') ElMessage.error('月报下载失败，请刷新后重试')
  } finally {
    loading.value = false
    await load()
  }
}
</script>

<template>
  <div v-if="enabled" class="monthly">
    <button class="entry" @click="visible = true; load()">
      经营月报
      <span v-if="unseen">{{ unseen }} 份待下载</span>
      <span v-if="failed" class="fail">{{ failed }} 项失败</span>
    </button>
    <el-drawer v-model="visible" title="经营月报" size="min(540px, 100vw)" append-to-body>
      <section class="archive" v-loading="loading">
        <p>每月 1 日 {{ runTime }}（北京时间）自动生成上月预结算版。下载核对后可确认归档。</p>
        <div class="actions">
          <input v-model="month" aria-label="补报月份" type="month" min="2000-01" :max="lastMonth" />
          <el-button :disabled="!missing || loading" @click="perform('generate')">补生成</el-button>
          <el-button @click="load">刷新</el-button>
        </div>
        <el-empty v-if="!rows.length" description="暂无历史月报" />
        <article v-for="row in rows" :key="row.id">
          <strong>{{ row.month }} · {{ row.confirmed ? '已核对正式版' : '预结算' }} V{{ row.version }}</strong>
          <p>{{ row.actor }} · {{ new Date(row.updated_at).toLocaleString('zh-CN', { timeZone: 'Asia/Shanghai' }) }}</p>
          <template v-if="row.state === 'ready'">
            <div class="actions">
              <el-button type="primary" @click="perform('download', row)">{{ row.unread ? '待查看 · 下载 Excel' : '再次下载' }}</el-button>
              <template v-if="newest.has(row.id)">
                <el-button @click="perform('refresh', row)">检查更新</el-button>
                <el-button v-if="!row.confirmed" :disabled="row.unread" @click="perform('confirm', row)">确认对账</el-button>
              </template>
            </div>
          </template>
          <template v-else-if="row.state === 'failed'">
            <p class="fail">{{ row.reason }}</p>
            <el-button @click="perform('retry', row)">重试</el-button>
          </template>
          <p v-else>正在生成，请稍后刷新</p>
        </article>
      </section>
    </el-drawer>
  </div>
</template>

<style scoped>
.monthly { margin: 10px 0; }
.entry { padding: 9px 14px; color: #5426bd; font-size: 14px; font-weight: 600; border: 1px solid #dacefd; background: #f5f2ff; border-radius: 10px; cursor: pointer; }
.entry span { margin-left: 8px; }
.fail { color: #ac3615; }
.archive p { color: #536075; font-size: 14px; line-height: 1.6; }
.archive .fail { color: #ac3615; }
.archive article { padding: 18px 0; border-bottom: 1px solid #e5e9f1; }
.archive input { border: 1px solid #dce2ec; padding: 6px; border-radius: 6px; min-width: 0; }
.actions { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.actions .el-button { margin: 0; }
</style>
