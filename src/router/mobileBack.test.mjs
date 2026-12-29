import test from 'node:test'
import assert from 'node:assert/strict'
import { mobileBack } from './mobileBack.mjs'
for (const [name,path,previous,result] of [
  ['OrderManage','/admin/orders','/admin/products','back'],
  ['OrderManage','/admin/orders','/admin/orders?q=x','/admin/dashboard'],
  ['OrderManage','/admin/orders','/terminal','/admin/dashboard'],
  ['EngineeringDetail','/admin/engineering/1',null,'/admin/engineering'],
  ['Purchase','/admin/products/inbound','/','/admin/products'],
  ['StaffInventory','/terminal/inventory','/terminal','back'],
  ['StaffInventory','/terminal/inventory','/admin/orders','/terminal']
]) {
  test(name + ' from ' + previous, () => {
    const router = {
      currentRoute: { value: { name, path } },
      resolve: url => ({ path: url.split('?')[0], name: url === '/terminal' ? 'StaffTerminal' : 'ProductManage' }),
      back: () => 'back',
      replace: url => url
    }
    assert.equal(mobileBack(router, previous), result)
  })
}
