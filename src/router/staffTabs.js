import { ref } from 'vue'
import { mobileBack } from './mobileBack.mjs'

export const staffAction = ref('')
export const staffSession = ref(0)
export function endStaffSession(router) {
  staffAction.value = ''
  staffSession.value++
  if (router.currentRoute.value.name === 'StaffInventory') router.replace('/terminal')
}

export function selectStaffTab(router, id) {
  if (router.currentRoute.value.name === 'StaffInventory') {
    if (id === 'inventory') return
    staffAction.value = id
    return mobileBack(router, window.history.state?.back)
  }
  if (id === 'inventory') return router.push('/terminal/inventory')
  staffAction.value = id
}
