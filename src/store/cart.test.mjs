import assert from 'node:assert/strict'
import test from 'node:test'
import { createPinia } from 'pinia'
import { useCartStore, useStaffCartStore } from './cart.js'

test('草稿跨路由保留，账号隔离，清空后更新幂等键', t => {
  const sessions = new Map([['pos_token', 'staff-a'], ['erp_token', 'admin']])
  globalThis.localStorage = { getItem: key => sessions.get(key) }
  t.after(() => { delete globalThis.localStorage })
  const pinia = createPinia()
  const staff = useStaffCartStore(pinia)
  staff.bindSession()
  const admin = useCartStore(pinia)
  admin.bindSession()
  assert.equal(staff.canCheckout, false)
  staff.addToCart({ id: 1, quantity: 1 })
  assert.equal(staff.missingPrice, true)
  staff.cart[0].price = 0
  assert.equal(staff.canCheckout, false)
  staff.cart[0].price = 2380
  staff.addToCart({ id: 2, quantity: 1, isGift: true })
  assert.equal(staff.canCheckout, true)
  staff.customerName = '测试客户'
  staff.depositAmount = 750
  staff.mixedPaymentAmounts[3] = 400
  const id = staff.clientRequestId
  const returned = useStaffCartStore(pinia)
  returned.bindSession()
  assert.equal(returned.clientRequestId, id)
  assert.equal(returned.customerName, '测试客户')
  assert.equal(returned.depositAmount, 750)
  assert.equal(returned.mixedPaymentAmounts[3], 400)
  assert.equal(admin.cart.length, 0)
  assert.equal(admin.customerName, '')
  sessions.set('pos_token', 'staff-b')
  returned.bindSession()
  assert.equal(returned.cart.length, 0)
  assert.equal(returned.customerName, '')
  assert.notEqual(returned.clientRequestId, id)
  admin.addToCart({ id: 1, price: 100, quantity: 1 })
  admin.customerPhone = '13800000000'
  const adminId = admin.clientRequestId
  admin.removeFromCart(0)
  assert.equal(admin.customerPhone, '')
  assert.notEqual(admin.clientRequestId, adminId)
})
