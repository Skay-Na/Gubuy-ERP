<script setup>
import { computed, ref } from 'vue'
import dayjs from 'dayjs'

const props = defineProps({
  start: { type: String, default: '' },
  end: { type: String, default: '' },
  single: Boolean,
  min: { type: String, default: '' },
  max: { type: String, default: '' }
})
const emit = defineEmits(['apply'])
const visible = ref(false)
const first = ref('')
const last = ref('')
const month = ref(dayjs().startOf('month'))
const iso = date => date.format('YYYY-MM-DD')
const blocked = date => Boolean((props.min && date < props.min) || (props.max && date > props.max))
const cells = computed(() => {
  const offset = (month.value.day() + 6) % 7
  return Array.from({ length: 42 }, (_, index) => iso(month.value.add(index - offset, 'day')))
})

function quickDates() {
  const today = dayjs()
  const date = iso(today)
  if (props.single) {
    return [1, 3, 7, 14, 30].map(days => {
      const next = iso(today.add(days, 'day'))
      return [days === 1 ? '明天' : days + '天后', next, next]
    })
  }
  const yesterday = iso(today.subtract(1, 'day'))
  return [
    ['今天', date, date], ['昨天', yesterday, yesterday],
    ['近7天', iso(today.subtract(6, 'day')), date], ['本月', iso(today.startOf('month')), date]
  ]
}

function open() {
  month.value = dayjs(props.start || undefined).startOf('month')
  first.value = ''
  last.value = ''
  visible.value = true
}

function choose(date) {
  if (props.single || !first.value || last.value) {
    first.value = date
    last.value = props.single ? date : ''
  } else if (date < first.value) {
    last.value = first.value
    first.value = date
  } else {
    last.value = date
  }
}

function apply(start, end) {
  visible.value = false
  emit('apply', start, end)
}
</script>

<template>
  <div class="period-select">
    <div class="quick">
      <button v-for="[label, from, to] in quickDates()" :key="label" type="button"
        :disabled="blocked(from) || blocked(to)" :class="{ selected: start === from && (single || end === to) }"
        @click="apply(from, to)">{{ label }}</button>
      <button type="button" @click="open">{{ single ? '选日期' : '自选区间' }}</button>
      <slot />
    </div>
    <div v-if="start" class="chosen">{{ start }}{{ !single && end && end !== start ? ' 至 ' + end : '' }}</div>
    <el-dialog v-model="visible" append-to-body :title="single ? '下次联系' : '查询日期'" width="min(380px, 95vw)">
      <div class="controls">
        <button type="button" aria-label="上一月" @click="month = month.subtract(1, 'month')">‹</button>
        <b>{{ month.format('YYYY 年 M 月') }}</b>
        <button type="button" aria-label="下一月" @click="month = month.add(1, 'month')">›</button>
      </div>
      <div class="week">
        <span v-for="day in '一二三四五六日'" :key="day">{{ day }}</span>
        <button v-for="date in cells" :key="date" type="button" :aria-label="date" :disabled="blocked(date)"
          :class="{ muted: !date.startsWith(month.format('YYYY-MM')), selected: date === first || date === last, between: date > first && date < last }"
          @click="choose(date)">{{ Number(date.slice(-2)) }}</button>
      </div>
      <div aria-live="polite">{{ !first ? (single ? '请选择日期' : '同一天点两次可查单日') : !last ? first + ' 起，请选结束日' : first === last ? first : first + ' 至 ' + last }}</div>
      <template #footer>
        <el-button @click="visible = false">取消</el-button>
        <el-button type="primary" :disabled="!last" @click="apply(first, last)">应用日期</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.period-select { min-width: 0; max-width: 100%; }
.quick, .controls { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; }
.controls { justify-content: space-between; }
button { min-height: 44px; border: 0; border-radius: 10px; padding: 0 10px; background: #f2f1fa; color: #403c62; font-size: 14px; cursor: pointer; }
button:disabled { opacity: .4; cursor: default; }
button.selected { color: white; background: var(--brand, #5843bb); }
.chosen { color: #514b76; font-size: 13px; margin-top: 6px; }
.week { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); text-align: center; margin: 12px 0; }
.week button { padding: 0; background: white; }
.week button.selected { background: var(--brand, #5843bb); }
.week .between { background: #e3f4ed; }
.week .muted:not(.selected) { color: #72758a; }
.week span { padding: 8px 0; }
</style>
