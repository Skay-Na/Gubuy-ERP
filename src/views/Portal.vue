<template>
  <div class="min-h-screen w-full bg-slate-900 flex items-center justify-center p-6 font-sans">
    <div class="max-w-4xl w-full grid md:grid-cols-2 gap-8">
      <!-- Admin Portal Card -->
      <div 
        @click="goToAdmin"
        class="group relative bg-slate-800 border border-slate-700 p-10 rounded-[2rem] shadow-2xl hover:bg-slate-700/50 hover:border-blue-500/50 transition-all cursor-pointer overflow-hidden"
      >
        <div class="absolute -right-10 -top-10 w-40 h-40 bg-blue-600/10 rounded-full blur-3xl group-hover:bg-blue-600/20 transition-all"></div>
        <div class="relative z-10">
          <div class="w-16 h-16 bg-blue-600 rounded-2xl flex items-center justify-center mb-6 shadow-lg shadow-blue-500/20 group-hover:scale-110 transition-transform">
            <el-icon size="32" color="white"><Management /></el-icon>
          </div>
          <h2 class="text-3xl font-black text-white mb-3 tracking-tight">管理后台</h2>
          <p class="text-slate-400 text-sm leading-relaxed mb-8">
            深度数据分析、库存全口径调拨、财务盈亏审计以及员工薪资管理。建议在办公室电脑端使用。
          </p>
          <div class="flex items-center text-blue-400 font-bold text-sm">
            进入管理系统 <el-icon class="ml-2 group-hover:translate-x-1 transition-transform"><Right /></el-icon>
          </div>
        </div>
      </div>

      <!-- Staff Terminal Card -->
      <div 
        @click="goToTerminal"
        class="group relative bg-slate-800 border border-slate-700 p-10 rounded-[2rem] shadow-2xl hover:bg-slate-700/50 hover:border-indigo-500/50 transition-all cursor-pointer overflow-hidden"
      >
        <div class="absolute -right-10 -top-10 w-40 h-40 bg-indigo-600/10 rounded-full blur-3xl group-hover:bg-indigo-600/20 transition-all"></div>
        <div class="relative z-10">
          <div class="w-16 h-16 bg-indigo-600 rounded-2xl flex items-center justify-center mb-6 shadow-lg shadow-indigo-500/20 group-hover:scale-110 transition-transform">
            <el-icon size="32" color="white"><Monitor /></el-icon>
          </div>
          <h2 class="text-3xl font-black text-white mb-3 tracking-tight">收银终端</h2>
          <p class="text-slate-400 text-sm leading-relaxed mb-8">
            专为门店营业员设计。快速查货、移动收银、自动计提成。适配平板与移动设备，极简操作流。
          </p>
          <div class="flex items-center text-indigo-400 font-bold text-sm">
            开启营业模式 <el-icon class="ml-2 group-hover:translate-x-1 transition-transform"><Right /></el-icon>
          </div>
        </div>
      </div>
    </div>

    <!-- Branding Footer -->
    <div class="absolute bottom-10 left-0 w-full text-center">
      <div class="text-slate-600 text-xs font-mono tracking-widest uppercase">
        WONCHON ERP & POS SYSTEM v2.0
      </div>
    </div>

    <!-- Admin Login / Init Dialog -->
    <el-dialog
      v-model="adminDialogVisible"
      :title="isInitialized ? '管理员身份验证' : '系统首次运行初始化'"
      width="360px"
      center
      destroy-on-close
      class="admin-login-dialog"
    >
      <div class="py-4">
        <p class="text-center text-slate-500 text-sm mb-6">
          {{ isInitialized ? '请输入管理员登录密码以继续' : '请设置系统管理员账号与密码' }}
        </p>
        
        <div v-if="!isInitialized" class="mb-4">
          <el-input 
            v-model="adminUsername" 
            placeholder="管理员用户名" 
            size="large"
            class="mb-4"
          />
          <el-input 
            v-model="adminPassword" 
            type="password" 
            placeholder="设置管理员密码" 
            show-password 
            size="large"
          />
        </div>

        <div v-if="isInitialized" class="mb-4">
          <el-input
            v-model="adminLoginUsername"
            placeholder="用户名（单管理员可留空）"
            size="large"
            class="mb-3"
            @keyup.enter="handleAdminLogin"
          />
          <el-input
            v-model="adminPassword"
            type="password"
            placeholder="登录密码"
            show-password
            size="large"
            @keyup.enter="handleAdminLogin"
          />
        </div>

        <el-button 
          v-if="isInitialized"
          type="primary" 
          size="large" 
          class="w-full !rounded-xl !h-12 font-bold shadow-lg shadow-blue-500/20" 
          :loading="loggingIn"
          @click="handleAdminLogin"
        >
          立即进入
        </el-button>

        <el-button 
          v-else
          type="success" 
          size="large" 
          class="w-full !rounded-xl !h-12 font-bold shadow-lg shadow-green-500/20" 
          :loading="initializing"
          @click="handleAdminInit"
        >
          完成初始化
        </el-button>
      </div>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { Management, Monitor, Right } from '@element-plus/icons-vue'
import { fetchAdminStatus, verifyAdmin, initAdmin } from '../api/auth'
import { ElMessage } from 'element-plus'

const router = useRouter()
const isInitialized = ref(true)
const adminUsername = ref('admin')
const initializing = ref(false)
const adminDialogVisible = ref(false)
const adminPassword = ref('')
const loggingIn = ref(false)
// 多管理员：可输入用户名登录（运维 3.4）；留空=单管理员旧行为，记忆上次登录用户名
const adminLoginUsername = ref(localStorage.getItem('erp_last_admin_username') || '')

const checkAdminStatus = async () => {
  try {
    const res = await fetchAdminStatus()
    if (res.data.code === 200) {
      isInitialized.value = res.data.initialized
    }
  } catch (error) {
    console.error('Failed to check admin status:', error)
  }
}

checkAdminStatus()

const goToAdmin = () => {
  adminDialogVisible.value = true
  adminPassword.value = ''
}

const handleAdminLogin = async () => {
  if (!adminPassword.value) return

  loggingIn.value = true
  try {
    const res = await verifyAdmin({
      username: adminLoginUsername.value.trim() || undefined,
      password: adminPassword.value
    })
    if (res.data.code === 200) {
      ElMessage.success('验证成功')
      // 保存 Token 和用户名，以便路由守卫放行和拦截器注入
      localStorage.setItem('erp_token', res.data.data.token)
      localStorage.setItem('erp_username', res.data.data.username)
      localStorage.setItem('erp_last_admin_username', res.data.data.username)
      adminDialogVisible.value = false
      router.push('/admin')
    }
  } catch (error) {
    ElMessage.error(error.response?.data?.msg || '验证失败，请检查密码')
  } finally {
    loggingIn.value = false
  }
}

const handleAdminInit = async () => {
  if (!adminUsername.value || !adminPassword.value) {
    ElMessage.warning('请填写用户名和密码')
    return
  }

  initializing.value = true
  try {
    const res = await initAdmin({
      username: adminUsername.value,
      password: adminPassword.value
    })
    if (res.data.code === 200) {
      ElMessage.success('系统初始化成功，请登录')
      isInitialized.value = true
      adminPassword.value = ''
    }
  } catch (error) {
    ElMessage.error(error.response?.data?.msg || '初始化失败')
  } finally {
    initializing.value = false
  }
}

const goToTerminal = () => {
  router.push('/terminal')
}
</script>

<style scoped>
@import url('https://fonts.googleapis.com/css2?family=Inter:wght@400;700;900&display=swap');
.font-sans {
  font-family: 'Inter', system-ui, -apple-system, sans-serif;
}
</style>
