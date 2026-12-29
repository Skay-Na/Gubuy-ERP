<script setup>
import { computed, ref } from 'vue'
import dayjs from 'dayjs'
import PeriodSelect from './PeriodSelect.vue'

const props = defineProps({ preview: Boolean, file: Object, today: String, orders: Array, busy: Boolean })
const emit = defineEmits(['save'])
const form = ref({ method: '', progress: '', need: '', note: '', stage: '继续跟进', plan: '', due: '', linked_order_id: null })
const ended = computed(() => ['完成', '不再需要'].includes(form.value.stage))
const tomorrow = computed(() => dayjs(props.today).add(1, 'day').format('YYYY-MM-DD'))
const lastContact = computed(() => props.file?.events?.findLast(event => event.kind === '联系'))
function toggleNeed(value) {
  const needs = form.value.need.split('、').filter(Boolean)
  form.value.need = (needs.includes(value) ? needs.filter(item => item !== value) : [...needs, value]).join('、')
}
</script>

<template>
  <form class="contact" @submit.prevent="!preview && emit('save', { ...form, revision: file.revision })">
    <h3>跟进填写模板</h3>
    <aside>
      先问装修到哪一步，再问还缺哪些家电，最后约好下一步。
      <details :open="preview">
        <summary>查看填写示例</summary>
        <p>微信 · 正在贴砖，预计下周装橱柜。</p>
        <p>需求　嵌入式冰箱、洗碗机。</p>
        <p>沟通结果　客户担心冰箱开门空间不足，已发尺寸图。</p>
        <p>下一步　周五联系设计师核对柜体尺寸。</p>
        <small>仅供参考，示例不会写入记录。</small>
      </details>
    </aside>
    <fieldset :disabled="preview" class="fields">
    <label>01　这次怎么联系的？
      <select v-model="form.method" required>
        <option disabled value="">选择联系渠道</option><option>电话</option><option>微信</option><option>到店</option>
      </select>
    </label>
    <label for="work-progress">02　装修到哪一步了？</label>
    <div class="chips">
      <button v-for="value in ['未开工','水电施工','贴砖','木工','装橱柜','准备入住','待确认']" :key="value"
        type="button" :aria-pressed="form.progress === value" @click="form.progress = value">{{ value }}</button>
    </div>
    <input id="work-progress" v-model="form.progress" required maxlength="200" placeholder="选上方进度，也可以直接填写">
    <label for="work-need">03　还需要哪些家电？</label>
    <div class="chips">
      <button v-for="value in ['冰箱','洗衣机','电视','烟灶','洗碗机','热水器','空调']" :key="value" type="button"
        :aria-pressed="form.need.split('、').includes(value)" @click="toggleNeed(value)">{{ value }}</button>
    </div>
    <input id="work-need" v-model="form.need" maxlength="200" required placeholder="可多选或补充，未知可填待确认">
    <button v-if="lastContact" type="button" @click="form.progress = lastContact.progress; form.need = lastContact.need">进度和需求与上次相同</button>
    <label>04　客户怎么说？这次谈到了什么？
      <textarea v-model="form.note" required maxlength="2000" rows="3" placeholder="写下客户的顾虑、回复和已办事项。未接通请如实记录。" />
    </label>
    <label>05　客户阶段
      <select v-model="form.stage"><option v-for="value in ['待定','继续跟进','部分转化','完成','不再需要']" :key="value">{{ value }}</option></select>
    </label>
    <label>后续成交
      <select v-model="form.linked_order_id" :required="form.stage === '部分转化'">
        <option :value="null">暂不关联</option>
        <option v-for="order in orders" :key="order.id" :value="order.id">{{ order.customer_name }} · {{ order.created_at.slice(0,10) }} · {{ order.order_no }}</option>
      </select>
    </label>
    <template v-if="!ended">
      <label>06　下一步做什么？（选填）
        <textarea v-model="form.plan" maxlength="1000" rows="2" placeholder="例如，带两套方案到店面谈" />
      </label>
      <span>下次什么时候联系？</span>
      <PeriodSelect single :min="tomorrow" :start="form.due" @apply="date => form.due = date" />
    </template>
    </fieldset>
    <el-button v-if="!preview" native-type="submit" type="primary" :loading="busy" :disabled="!ended && !form.due">保存跟进记录</el-button>
  </form>
</template>

<style scoped>
.contact, .fields, label { display: grid; gap: 10px; min-width: 0; }
.contact { padding: 16px 0; color: #39345b; }
aside { padding: 14px; border-radius: 14px; background: #eeeaff; }
summary { cursor: pointer; padding: 10px 0; }
.chips { display: flex; flex-wrap: wrap; gap: 6px; }
button, select, textarea, input { border: 1px solid #deddeb; border-radius: 10px; background: white; min-width: 0; min-height: 44px; padding: 9px; font-size: 16px; }
button[aria-pressed=true] { background: #e3f4ed; color: #215545; border-color: #68ab8d; }
</style>
