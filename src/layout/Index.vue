<template>
  <div class="h-[100dvh] w-full bg-[#f6f9fc] flex flex-col md:flex-row overflow-hidden relative font-sans text-slate-800 tracking-tight">
    
    <header class="md:hidden shrink-0 grid grid-cols-[1fr_auto_1fr] items-center bg-white border-b border-slate-200 px-2 py-1">
      <button v-if="router.currentRoute.value.name !== 'Dashboard'" type="button" class="justify-self-start flex items-center min-h-[44px] px-1 text-indigo-600 font-medium" @click="goBack">
        <svg aria-hidden="true" width="20" height="20" viewBox="0 0 20 20" fill="none"><path d="M13 3l-7 7 7 7" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>
        返回
      </button>
      <span v-else class="pl-2 text-indigo-600 font-bold">美的</span>
      <span class="truncate max-w-[48vw] font-semibold text-slate-900">{{ router.currentRoute.value.meta.title }}</span>
      <button type="button" aria-label="打开菜单" @click="mobileMenuOpen = true" class="justify-self-end p-2.5 text-slate-500 hover:text-slate-900 transition-colors rounded-full hover:bg-slate-100 flex-shrink-0">
        <div class="w-6 h-6 flex-shrink-0 flex items-center justify-center">
          <svg class="w-6 h-6" style="width: 24px; height: 24px;" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 6h16M4 12h16M4 18h16"></path>
          </svg>
        </div>
      </button>
    </header>

    <!-- Mobile Sidebar Drawer Background -->
    <transition name="el-fade-in">
      <div v-if="mobileMenuOpen" data-back-layer class="md:hidden fixed inset-0 z-[60] bg-slate-900/40 backdrop-blur-sm" @click="mobileMenuOpen = false"></div>
    </transition>

    <aside 
      :class="[
        mobileMenuOpen ? 'translate-x-0' : '-translate-x-full md:translate-x-0',
        isCollapsed ? 'md:w-[72px]' : 'md:w-[236px]'
      ]" 
      class="fixed md:relative top-0 left-0 w-[280px] h-full bg-white border-r border-slate-200/70 z-[70] md:z-50 transition-all duration-300 ease-[cubic-bezier(0.16,1,0.3,1)] flex flex-col shadow-2xl md:shadow-none"
    >
      <!-- PC/Mobile Logo Section -->
      <div class="side-brand" :class="{ 'is-rail': isCollapsed && !mobileMenuOpen }">
        <div class="side-brand-mark">E</div>
        <span v-if="!isCollapsed || mobileMenuOpen" class="side-brand-text">美的智慧 ERP</span>
        <!-- Close Button for Mobile -->
        <button @click="mobileMenuOpen = false" aria-label="关闭菜单" class="md:hidden side-brand-close">
          <el-icon :size="20"><Close /></el-icon>
        </button>
      </div>

      <nav class="side-nav" :class="{ 'is-rail': isIconRail }">
        <div v-if="mobileMenuOpen" class="side-user">
          <div class="side-user-avatar">{{ adminInitial }}</div>
          <div class="side-user-meta">
            <div class="side-user-name">{{ adminName }}</div>
            <div class="side-user-role">管理员</div>
          </div>
        </div>

        <template v-for="row in navRows" :key="row.type === 'group' ? 'g-' + row.key : row.path">
          <!-- 分组头：图标栏模式下退化为一条细分割线 -->
          <div v-if="row.type === 'group'" class="side-group">
            <!-- 移动端抽屉不折叠，组头只作静态标签，避免出现点了没反应的箭头 -->
            <div v-if="mobileMenuOpen" class="side-group-label">{{ row.title }}</div>
            <button v-else-if="!isIconRail"
                    class="side-group-btn"
                    :class="{ 'is-collapsed': row.collapsed }"
                    @click="toggleGroup(row.key)">
              <span>{{ row.title }}</span>
              <svg class="side-chevron" :class="{ 'is-collapsed': row.collapsed }"
                   width="10" height="10" viewBox="0 0 10 10" fill="none" aria-hidden="true">
                <path d="M2.2 3.8 5 6.4 7.8 3.8" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round" />
              </svg>
            </button>
            <div v-else class="side-divider"></div>
          </div>

          <router-link v-else :to="row.path" custom v-slot="{ isActive, navigate }">
            <div class="side-item" :class="{ 'is-active': isActive }" @click="() => { mobileMenuOpen = false; afterLayerClose(navigate) }">
              <span class="side-icon"><component :is="row.icon" /></span>
              <span v-if="!isIconRail" class="side-label">{{ row.title }}</span>
            </div>
          </router-link>
        </template>
      </nav>

      <!-- Collapse Toggle & Profile (PC Only) -->
      <div class="side-foot">
        <button class="side-collapse" @click="isCollapsed = !isCollapsed" aria-label="收起侧边栏">
          <el-icon class="side-collapse-icon" :class="{ 'is-collapsed': isCollapsed }"><Fold /></el-icon>
        </button>

        <el-popover
          placement="top-start"
          :width="300"
          trigger="click"
          @show="loadAdminAccounts"
          popper-style="border-radius: 12px; padding: 18px; box-shadow: 0 12px 32px -8px rgba(15, 23, 42, 0.12), 0 2px 8px -2px rgba(15, 23, 42, 0.06); border: 1px solid #eef2f7;"
        >
          <template #reference>
            <div class="side-profile" :class="{ 'is-rail': isCollapsed }">
              <div class="side-profile-avatar">{{ adminInitial }}</div>
              <div v-if="!isCollapsed" class="side-profile-meta">
                <span class="side-profile-name">{{ adminName }}</span>
                <span class="side-profile-role">管理员</span>
              </div>
            </div>
          </template>
          
          <div class="space-y-4">
            <div class="flex items-center gap-3 mb-2">
              <div class="side-pop-avatar">{{ adminInitial }}</div>
              <div>
                <div class="font-semibold text-[13px] text-slate-900">{{ adminName }}</div>
                <div class="text-xs text-slate-400 mt-0.5">登录账号：{{ adminName }}</div>
              </div>
            </div>
            
            <div class="pt-4 border-t border-slate-100">
              <h4 class="text-[11px] font-semibold text-slate-400 mb-3">修改登录密码</h4>
              <div class="space-y-3">
                <el-input v-model="pwdForm.old" type="password" placeholder="当前密码" show-password size="default" />
                <el-input v-model="pwdForm.new" type="password" placeholder="新密码" show-password size="default" />
                <el-input v-model="pwdForm.confirm" type="password" placeholder="确认新密码" show-password size="default" />
                <el-button type="primary" class="w-full !rounded-lg" :loading="pwdLoading" @click="handleUpdatePwd">
                  保存新密码
                </el-button>
              </div>
            </div>

            <div class="pt-4 border-t border-slate-100">
              <h4 class="text-[11px] font-semibold text-slate-400 mb-3">管理员账号（多人共管可区分操作人）</h4>
              <div class="space-y-1 mb-3 max-h-28 overflow-y-auto">
                <div v-for="acc in adminAccounts" :key="acc.id" class="flex items-center justify-between text-xs px-2 py-1.5 rounded-lg bg-slate-50">
                  <span class="font-bold text-slate-700">{{ acc.username }}</span>
                  <span class="text-slate-300 text-[10px]">{{ String(acc.created_at || '').slice(0, 10) }}</span>
                </div>
              </div>
              <div class="space-y-2">
                <el-input v-model="newAdmin.username" placeholder="新用户名" size="small" />
                <el-input v-model="newAdmin.password" type="password" placeholder="密码（至少 6 位）" show-password size="small" />
                <el-button type="primary" size="small" class="w-full !rounded-lg" :loading="creatingAdmin" @click="handleCreateAdmin">
                  新增管理员账号
                </el-button>
              </div>
            </div>

            <div class="pt-2">
              <el-button type="danger" link class="w-full !justify-start" @click="handleLogout">
                <el-icon class="mr-2"><SwitchButton /></el-icon> 退出系统
              </el-button>
            </div>
          </div>
        </el-popover>
      </div>
    </aside>

    <!-- Main Content Area -->
    <main class="min-w-0 flex-1 overflow-hidden flex flex-col relative z-0" style="background:#f6f9fc">
      <router-view v-slot="{ Component, route }">
        <KeepAlive :max="5">
          <TabPane v-if="cachedPages.includes(route.name)" :key="route.name">
            <component :is="Component" />
          </TabPane>
        </KeepAlive>
        <TabPane v-if="!cachedPages.includes(route.name)">
          <component :is="Component" />
        </TabPane>
      </router-view>
      <MobileTabs @select="selectTab" />
    </main>
  </div>
</template>

<script setup>
import MobileTabs from '../components/MobileTabs.vue'
import TabPane from '../components/TabPane.vue'
import { useCartStore } from '../store/cart'
import { afterLayerClose } from '../router/layers'

const cart = useCartStore()
const cachedPages = (window.matchMedia('(max-width: 767px)').matches || navigator.maxTouchPoints > 0) ? ['Dashboard', 'POS', 'OrderManage', 'ProductManage'] : []
function selectTab(id) {
  if (id === 'more') mobileMenuOpen.value = true
  else if (router.currentRoute.value.path !== '/admin/' + id) router.push('/admin/' + id)
}
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import {
  DataLine,
  ShoppingCart,
  Box,
  Memo,
  Fold,
  User,
  SwitchButton,
  Close,
  Setting,
  Money,
  EditPen,
  Clock,
  Wallet,
  Suitcase
} from '@element-plus/icons-vue'
import { mobileBack } from '../router/mobileBack.mjs'
import { useRouter } from 'vue-router'
import { updateAdminPassword } from '../api/auth'
import { clearAuth } from '../utils/request'
import { ElMessage } from 'element-plus'

const router = useRouter()
const mobileMenuOpen = ref(false)
const isCollapsed = ref(false)

// 登录态动态读取：不再硬编码姓名（2026-12-11 审查 UI-7）
const adminName = computed(() => localStorage.getItem('erp_username') || 'admin')
const adminInitial = computed(() => (adminName.value || 'A').charAt(0).toUpperCase())

function goBack() {
  mobileBack(router, window.history.state?.back)
}

const pwdLoading = ref(false)
const pwdForm = ref({ old: '', new: '', confirm: '' })

const handleUpdatePwd = async () => {
  if (!pwdForm.value.old || !pwdForm.value.new) {
    ElMessage.warning('密码不能为空')
    return
  }
  if (pwdForm.value.new !== pwdForm.value.confirm) {
    ElMessage.warning('两次新密码输入不一致')
    return
  }

  pwdLoading.value = true
  try {
    const res = await updateAdminPassword({
      old_password: pwdForm.value.old,
      new_password: pwdForm.value.new
    })
    if (res.data.code === 200) {
      ElMessage.success('密码修改成功')
      pwdForm.value = { old: '', new: '', confirm: '' }
    }
  } catch (error) {
    ElMessage.error(error.response?.data?.msg || '修改失败')
  } finally {
    pwdLoading.value = false
  }
}

onUnmounted(() => {
  if (!localStorage.getItem('erp_token')) cart.clearCart()
})

const handleLogout = () => {
  // 退出前清空本地登录态，避免返回门户后残留 Token
  clearAuth()
  router.push('/')
}

// ---------- 多管理员账号管理（2026-12-11 审查 运维3.4） ----------
import { fetchAdminAccounts, createAdminAccount } from '../api/auth'

const adminAccounts = ref([])
const newAdmin = ref({ username: '', password: '' })
const creatingAdmin = ref(false)

const loadAdminAccounts = async () => {
  try {
    const res = await fetchAdminAccounts()
    if (res.data.code === 200) adminAccounts.value = res.data.data || []
  } catch (error) { /* 列表拉取失败静默降级 */ }
}

const handleCreateAdmin = async () => {
  if (!newAdmin.value.username.trim() || !newAdmin.value.password) {
    ElMessage.warning('请填写新用户名和密码')
    return
  }
  if (newAdmin.value.password.length < 6) {
    ElMessage.warning('密码至少 6 位')
    return
  }
  creatingAdmin.value = true
  try {
    const res = await createAdminAccount({ username: newAdmin.value.username.trim(), password: newAdmin.value.password })
    if (res.data.code === 200) {
      ElMessage.success('管理员账号已创建')
      newAdmin.value = { username: '', password: '' }
      await loadAdminAccounts()
    }
  } catch (error) {
    ElMessage.error(error.response?.data?.msg || '创建失败')
  } finally {
    creatingAdmin.value = false
  }
}

const handleKeydown = (e) => {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'b') {
    const tagName = e.target.tagName.toLowerCase()
    if (tagName !== 'input' && tagName !== 'textarea' && tagName !== 'select' && !e.target.isContentEditable) {
      e.preventDefault()
      isCollapsed.value = !isCollapsed.value
    }
  }
}

onMounted(() => {
  window.addEventListener('keydown', handleKeydown)
})

onUnmounted(() => {
  window.removeEventListener('keydown', handleKeydown)
})

// 菜单按业务域分组：分组做的是「分类」不是「藏东西」，默认只收起最低频的后台管理组
const MENU_GROUPS = [
  {
    key: 'insight',
    title: '经营分析',
    items: [
      { title: '看板', path: '/admin/dashboard', icon: DataLine }
    ]
  },
  {
    key: 'business',
    title: '日常经营',
    items: [
      { title: '收银', path: '/admin/pos', icon: ShoppingCart },
      { title: '商品', path: '/admin/products', icon: Box },
      { title: '订单', path: '/admin/orders', icon: Memo },
      { title: '国补', path: '/admin/subsidy', icon: Money }
    ]
  },
  {
    key: 'finance',
    title: '财务与工程',
    items: [
      { title: '记账', path: '/admin/bookkeeping', icon: EditPen },
      { title: '财务', path: '/admin/finance', icon: Wallet },
      { title: '工程', path: '/admin/engineering', icon: Suitcase }
    ]
  },
  {
    key: 'admin',
    title: '后台管理',
    defaultCollapsed: true, // 员工/系统设置使用频率最低，默认收起给菜单留白
    items: [
      { title: '员工', path: '/admin/employees', icon: User },
      { title: '历史操作', path: '/admin/history', icon: Clock },
      { title: '系统设置', path: '/admin/settings', icon: Setting }
    ]
  }
]

const MENU_COLLAPSE_KEY = 'erp_menu_collapsed_groups'
const DEFAULT_COLLAPSED_GROUPS = MENU_GROUPS.filter(group => group.defaultCollapsed).map(group => group.key)

const loadCollapsedGroups = () => {
  try {
    const raw = localStorage.getItem(MENU_COLLAPSE_KEY)
    if (raw === null) return [...DEFAULT_COLLAPSED_GROUPS]
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return [...DEFAULT_COLLAPSED_GROUPS]
    // 过滤掉已不存在的分组 key，避免历史数据留下脏状态
    return parsed.filter(key => MENU_GROUPS.some(group => group.key === key))
  } catch {
    return [...DEFAULT_COLLAPSED_GROUPS]
  }
}

const collapsedGroups = ref(loadCollapsedGroups())

const saveCollapsedGroups = () => {
  try {
    localStorage.setItem(MENU_COLLAPSE_KEY, JSON.stringify(collapsedGroups.value))
  } catch {
    /* 隐私模式下 localStorage 可能不可写，折叠状态不持久化即可，不影响功能 */
  }
}

// 侧边栏收起成图标条时不再分组，全部平铺（否则只剩组头没有入口）
const isIconRail = computed(() => isCollapsed.value && !mobileMenuOpen.value)

// 一维渲染序列：组头与菜单项混排，模板只做一次 v-for，避免两套重复模板
const navRows = computed(() => {
  const rows = []
  for (const group of MENU_GROUPS) {
    const collapsed = !isIconRail.value && !mobileMenuOpen.value && collapsedGroups.value.includes(group.key)
    // 图标栏模式下第一条分割线没有意义，只从第二个分组开始画
    if (!isIconRail.value || rows.length > 0) {
      rows.push({ type: 'group', key: group.key, title: group.title, collapsed })
    }
    if (collapsed) continue
    for (const item of group.items) rows.push({ type: 'item', ...item })
  }
  return rows
})

const toggleGroup = (key) => {
  if (isIconRail.value) return
  const index = collapsedGroups.value.indexOf(key)
  if (index >= 0) collapsedGroups.value.splice(index, 1)
  else collapsedGroups.value.push(key)
  saveCollapsedGroups()
}

// 进到某个分组的页面时自动展开该组，避免「人在页面里，菜单里却找不到它」
watch(
  () => router.currentRoute.value.path,
  (path) => {
    const hit = MENU_GROUPS.find(group =>
      group.items.some(item => path === item.path || path.startsWith(item.path + '/'))
    )
    if (!hit || !collapsedGroups.value.includes(hit.key)) return
    collapsedGroups.value = collapsedGroups.value.filter(key => key !== hit.key)
    saveCollapsedGroups()
  },
  { immediate: true }
)
</script>

<style>
/* CSS transition for router view - very smooth like Linear */
.page-fade-enter-active,
.page-fade-leave-active {
  transition: opacity 0.25s ease, transform 0.25s cubic-bezier(0.16, 1, 0.3, 1);
}

.page-fade-enter-from {
  opacity: 0;
  transform: translateY(8px);
}

.page-fade-leave-to {
  opacity: 0;
  transform: translateY(-8px);
}

/* Custom styles for mobile aside shadow */
@media (max-width: 768px) {
  .translate-x-0 {
    box-shadow: 20px 0 50px -10px rgba(0, 0, 0, 0.3);
  }
}
</style>

<style scoped>
/* 侧边栏视觉规范（对标 Linear / Stripe）：
   小图标、小圆角、零渐变、零投影；层级靠留白与字重，不靠色块堆砌。
   品牌色只出现在 logo、选中项图标与选中底色的极淡染色上。 */

.side-brand {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-shrink: 0;
  padding: 14px 10px 10px 14px;
}
.side-brand.is-rail { justify-content: center; padding: 14px 0 10px; }
.side-brand-mark {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  flex: 0 0 32px;
  border-radius: 9px;
  background: linear-gradient(135deg, #635bff 0%, #7c74ff 100%);
  box-shadow: 0 1px 3px rgba(99, 91, 255, 0.28);
  color: #fff;
  font-size: 15px;
  font-weight: 700;
}
.side-brand-text {
  font-size: 14px;
  font-weight: 600;
  color: #0f172a;
  letter-spacing: -0.01em;
  white-space: nowrap;
  overflow: hidden;
}
.side-brand-close { margin-left: auto; padding: 4px; color: #94a3b8; flex: 0 0 auto; }

.side-nav {
  flex: 1 1 0;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  padding: 2px 8px 10px;
  scrollbar-width: thin;
  scrollbar-color: #e2e8f0 transparent;
}
.side-nav::-webkit-scrollbar { width: 5px; }
.side-nav::-webkit-scrollbar-thumb { background: #e2e8f0; border-radius: 999px; }
.side-nav::-webkit-scrollbar-track { background: transparent; }

/* 分组标题：比正文小一档、中等灰度，靠上留白分隔，不与菜单项抢视觉焦点 */
.side-group { margin-top: 18px; }
.side-group-label {
  padding: 0 10px 6px;
  font-size: 12.5px;
  font-weight: 600;
  color: #64748b;
  letter-spacing: 0.02em;
}
.side-group-btn {
  display: flex;
  align-items: center;
  gap: 4px;
  width: 100%;
  height: 24px;
  margin-bottom: 2px;
  padding: 0 10px;
  border-radius: 5px;
  font-size: 12.5px;
  font-weight: 600;
  color: #64748b;
  letter-spacing: 0.02em;
  transition: color 0.13s ease;
}
.side-group-btn:hover { color: #0f172a; }
.side-group-btn.is-collapsed { color: #94a3b8; }
.side-chevron { flex: 0 0 auto; opacity: 0.85; transition: transform 0.16s ease; }
.side-chevron.is-collapsed { transform: rotate(-90deg); }

.side-item {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 32px;
  margin-bottom: 1px;
  padding: 0 10px;
  border-radius: 6px;
  cursor: pointer;
  font-size: 13px;
  font-weight: 400;
  color: #475569;
  transition: background-color 0.13s ease, color 0.13s ease;
}
.side-item:hover { background: #f4f6f9; color: #0f172a; }
.side-item.is-active { background: #eef0ff; color: #4338ca; font-weight: 600; }

.side-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 17px;
  height: 17px;
  flex: 0 0 17px;
  color: #94a3b8;
  transition: color 0.13s ease;
}
.side-icon :deep(svg) { width: 17px; height: 17px; }
.side-item:hover .side-icon { color: #64748b; }
.side-item.is-active .side-icon { color: #635bff; }

.side-label { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }

/* 图标栏模式：不再分组，靠细分割线示意，图标居中 */
.side-nav.is-rail { padding: 2px 0 10px; }
.side-nav.is-rail .side-group { margin-top: 0; }
.side-divider { height: 1px; margin: 9px 14px; background: #eef2f7; }
.side-nav.is-rail .side-item {
  justify-content: center;
  width: 38px;
  height: 34px;
  margin: 2px auto;
  padding: 0;
  border-radius: 7px;
}
.side-nav.is-rail .side-icon,
.side-nav.is-rail .side-icon :deep(svg) { width: 18px; height: 18px; flex-basis: 18px; }

.side-foot {
  display: flex;
  flex-direction: column;
  gap: 4px;
  flex-shrink: 0;
  padding: 8px 10px 12px;
  border-top: 1px solid #f4f6fa;
}
.side-collapse {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: 30px;
  border-radius: 6px;
  color: #cbd5e1;
  transition: background-color 0.13s ease, color 0.13s ease;
}
.side-collapse:hover { background: #f5f7fa; color: #64748b; }
.side-collapse-icon { transition: transform 0.3s ease; }
.side-collapse-icon.is-collapsed { transform: rotate(180deg); }

.side-profile {
  display: flex;
  align-items: center;
  gap: 9px;
  width: 100%;
  padding: 5px 6px;
  border-radius: 7px;
  cursor: pointer;
  transition: background-color 0.13s ease;
}
.side-profile:hover { background: #f5f7fa; }
.side-profile.is-rail { justify-content: center; padding: 4px 0; }
.side-profile-avatar,
.side-pop-avatar {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  flex: 0 0 28px;
  border-radius: 8px;
  background: #eef2f7;
  color: #475569;
  font-size: 12px;
  font-weight: 600;
}
.side-pop-avatar { width: 32px; height: 32px; flex-basis: 32px; border-radius: 9px; }
.side-profile-meta { display: flex; flex-direction: column; min-width: 0; }
.side-profile-name { font-size: 12.5px; font-weight: 600; color: #0f172a; line-height: 1.3; }
.side-profile-role { font-size: 10.5px; color: #94a3b8; line-height: 1.3; }

.side-user { display: flex; align-items: center; gap: 10px; padding: 6px 6px 14px; margin-bottom: 4px; border-bottom: 1px solid #f4f6fa; }
.side-user-avatar {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  flex: 0 0 32px;
  border-radius: 9px;
  background: #eef2f7;
  color: #475569;
  font-size: 13px;
  font-weight: 600;
}
.side-user-meta { min-width: 0; }
.side-user-name { font-size: 13px; font-weight: 600; color: #0f172a; }
.side-user-role { font-size: 11px; color: #94a3b8; }

/* 移动端抽屉：同一套视觉，触控目标放大 */
@media (max-width: 767px) {
  .side-foot { display: none; }
  .side-item { height: 42px; font-size: 14px; border-radius: 8px; }
  .side-icon,
  .side-icon :deep(svg) { width: 19px; height: 19px; flex-basis: 19px; }
  .side-group-label { font-size: 12px; }
}
</style>
