import { defineStore } from 'pinia'
import { computed, reactive, toRefs } from 'vue'

function newDraft() {
  return {
    cart: [],
    clientRequestId: globalThis.crypto?.randomUUID?.() ?? `req-${Date.now()}-${Math.random().toString(36).slice(2)}`,
    customerName: '', customerPhone: '', customerAddress: '', referrerName: '',
    employeeId: null, isBossCustomer: false, orderType: 1, deliveryMethod: 4,
    paymentMethod: 1, mixedPaymentAmounts: { 1: 0, 2: 0, 3: 0, 5: 0 },
    isSubsidized: false, isTradeIn: false, tradeInAmount: 0,
    tradeInAccountId: null, tradeInType: '', tradeInRemark: '',
    isDepositMode: false, depositAmount: 0, wipeZeroAmount: 0,
    useBackdate: false, backdateTime: '', activeSection: 'customer'
  }
}

function createCheckoutStore(id, tokenKey) {
  return defineStore(id, () => {
    // 仅跨路由保留，客户信息和支付资料不写入浏览器持久存储。
    const draft = reactive(newDraft())
    let session = null
    const missingPrice = computed(() => draft.cart.some(item =>
      !item.isGift && (!Number.isFinite(item.price) || item.price <= 0)
    ))
    const canCheckout = computed(() => draft.cart.length > 0 && !missingPrice.value)

    function clearCart() {
      Object.assign(draft, newDraft())
    }

    function bindSession() {
      const token = localStorage.getItem(tokenKey)
      if (!token || token !== session) clearCart()
      session = token
    }

    function addToCart(item) {
      const existing = draft.cart.find(row => row.id === item.id)
      if (existing) existing.quantity += item.quantity || 1
      else draft.cart.push({ ...item })
    }

    function removeFromCart(index) {
      draft.cart.splice(index, 1)
      if (!draft.cart.length) clearCart()
    }

    return { ...toRefs(draft), missingPrice, canCheckout, bindSession, clearCart, addToCart, removeFromCart }
  })
}

export const useCartStore = createCheckoutStore('cart', 'erp_token')
export const useStaffCartStore = createCheckoutStore('staffCart', 'pos_token')
