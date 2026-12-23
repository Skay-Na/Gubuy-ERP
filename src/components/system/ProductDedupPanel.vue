<template>
  <el-dialog v-model="visible" title="商品重复筛查" width="min(1100px, 96vw)" destroy-on-close @open="loadGroups">
    <div class="mb-4 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm leading-6 text-amber-900">
      系统自动比对商品名称（忽略大小写、全半角、标点与空白）找出疑似重复录入的商品。请选择每组的主商品后执行合并：
      订单/入库/库存流水等引用将自动迁移到主商品，库存四项相加，被并入商品停用但保留历史可追溯。
    </div>
    <div v-loading="loading" class="min-h-[200px]">
      <el-empty v-if="!loading && groups.length === 0" description="未发现重复商品" />
      <div v-for="(group, gi) in groups" :key="gi" class="mb-4 p-6 bg-slate-50 rounded-2xl border border-slate-100">
        <div class="flex items-center justify-between mb-3 flex-wrap gap-2">
          <div class="flex items-center gap-2">
            <el-tag :type="tagType(group.group_type)" effect="dark" size="small" round>{{ groupLabel(group.group_type) }}</el-tag>
            <span class="text-sm text-slate-500">{{ group.category_name }} · {{ group.products.length }} 个商品</span>
          </div>
          <el-button type="primary" class="!rounded-xl font-bold" :loading="merging" @click="confirmMerge(group, gi)">合并到主商品</el-button>
        </div>
        <el-table :data="group.products" size="small">
          <el-table-column label="主商品" width="66" align="center">
            <template #default="{ row }">
              <el-radio v-model="masterSelection[gi]" :value="row.id" @change="resetSelections(group, gi)" />
            </template>
          </el-table-column>
          <el-table-column label="并入" width="66" align="center">
            <template #default="{ row }">
              <el-checkbox v-model="mergeSelection[gi][row.id]" :disabled="row.id === masterSelection[gi]" />
            </template>
          </el-table-column>
          <el-table-column label="名称" min-width="170">
            <template #default="{ row }"><span class="font-bold text-slate-800">{{ row.name }}</span></template>
          </el-table-column>
          <el-table-column label="备注" min-width="90">
            <template #default="{ row }">{{ row.remark || '-' }}</template>
          </el-table-column>
          <el-table-column label="分类" width="100">
            <template #default="{ row }">{{ row.category_name }}</template>
          </el-table-column>
          <el-table-column label="库存" width="190" align="right">
            <template #default="{ row }">
              <p class="font-bold text-slate-800">{{ row.store_stock + row.sample_stock + row.cloud_stock + row.main_stock }}</p>
              <p class="text-[11px] text-slate-400">门店{{ row.store_stock }} · 样机{{ row.sample_stock }} · 云仓{{ row.cloud_stock }} · 主仓{{ row.main_stock }}</p>
            </template>
          </el-table-column>
          <el-table-column label="最新进价" width="90" align="right">
            <template #default="{ row }">¥{{ Number(row.latest_cost || 0).toFixed(2) }}</template>
          </el-table-column>
          <el-table-column label="订单引用" width="80" align="center">
            <template #default="{ row }">
              <span :class="row.order_count > 0 ? 'font-bold text-amber-700' : 'text-slate-400'">{{ row.order_count }}</span>
            </template>
          </el-table-column>
          <el-table-column label="建档时间" width="110">
            <template #default="{ row }">{{ formatDate(row.created_at) }}</template>
          </el-table-column>
        </el-table>
      </div>
    </div>
  </el-dialog>
</template>

<script setup>
import { h, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { fetchDuplicateProducts, mergeProducts } from '../../api/products'

const visible = defineModel({ default: false })
const loading = ref(false)
const merging = ref(false)
const groups = ref([])
// 每组的选择状态：主商品单选 + 待并入多选，按组下标索引
const masterSelection = ref({})
const mergeSelection = ref({})

const groupLabel = type => ({ exact: '完全重复', cross_category: '跨分类同名', similar: '疑似相似' }[type] || type)
const tagType = type => ({ exact: 'danger', cross_category: 'warning', similar: 'info' }[type] || 'info')
const formatDate = value => (value ? String(value).slice(0, 10) : '-')

const loadGroups = async () => {
  loading.value = true
  try {
    const res = await fetchDuplicateProducts()
    groups.value = res.data?.data?.groups || []
    initSelections()
  } catch {
    ElMessage.error('扫描重复商品失败，请稍后重试')
  } finally {
    loading.value = false
  }
}

const initSelections = () => {
  masterSelection.value = {}
  mergeSelection.value = {}
  groups.value.forEach((group, gi) => {
    // 默认主商品：订单引用数最多；并列时取建档最早（组内已按建档时间升序，遍历取第一个最大值）
    let best = group.products[0]
    for (const p of group.products) {
      if ((p.order_count || 0) > (best.order_count || 0)) best = p
    }
    masterSelection.value[gi] = best.id
    const marks = {}
    group.products.forEach(p => { marks[p.id] = p.id !== best.id })
    mergeSelection.value[gi] = marks
  })
}

// 主商品切换后，重置并入勾选为"其余全选"
const resetSelections = (group, gi) => {
  const marks = {}
  group.products.forEach(p => { marks[p.id] = p.id !== masterSelection.value[gi] })
  mergeSelection.value[gi] = marks
}

const confirmMerge = async (group, gi) => {
  const masterId = masterSelection.value[gi]
  const mergeIds = group.products.filter(p => p.id !== masterId && mergeSelection.value[gi]?.[p.id]).map(p => p.id)
  if (!mergeIds.length) {
    ElMessage.warning('请先勾选要并入的商品')
    return
  }
  // 后端同样限制 1~5 个，提前拦截避免提交后报错
  if (mergeIds.length > 5) {
    ElMessage.warning('单次最多并入 5 个商品')
    return
  }
  const master = group.products.find(p => p.id === masterId)
  const merged = group.products.filter(p => mergeIds.includes(p.id))
  const orderRefs = merged.reduce((s, p) => s + (p.order_count || 0), 0)
  const sum = key => merged.reduce((s, p) => s + (p[key] || 0), 0)
  const stock = {
    store: master.store_stock + sum('store_stock'),
    sample: master.sample_stock + sum('sample_stock'),
    cloud: master.cloud_stock + sum('cloud_stock'),
    main: master.main_stock + sum('main_stock'),
  }
  const crossCat = merged.some(p => p.category_id !== master.category_id)
  try {
    await ElMessageBox.confirm(
      h('div', { style: 'font-size:13px;line-height:1.8' }, [
        h('p', null, `即将把 ${merged.length} 个商品并入主商品「${master.name}」：`),
        h('p', null, `· 待并入：${merged.map(p => p.name).join('、')}`),
        h('p', null, `· 将迁移订单引用 ${orderRefs} 条（未取消订单明细，另含入库/盘点/库存流水等全部历史引用）`),
        h('p', null, `· 库存将合并为：门店 ${stock.store} / 样机 ${stock.sample} / 云仓 ${stock.cloud} / 主仓 ${stock.main}`),
        h('p', { style: 'color:#e11d48;margin-top:8px;font-size:12px' }, '被并入商品将停用并保留历史追溯，此操作不可自动撤销，请确认无误。'),
      ]),
      '确认合并商品',
      { confirmButtonText: '确认合并', cancelButtonText: '取消', type: 'warning' }
    )
  } catch {
    return
  }
  merging.value = true
  try {
    const res = await mergeProducts({ master_id: masterId, merge_ids: mergeIds })
    ElMessage.success(res.data?.msg || '合并成功')
    if (res.data?.data?.cross_category_merged || crossCat) {
      ElMessage.warning('本次合并包含跨分类商品，请注意核对账务口径')
    }
    await loadGroups()
  } catch (error) {
    ElMessage.error(error.response?.data?.msg || '合并失败，请稍后重试')
  } finally {
    merging.value = false
  }
}
</script>
