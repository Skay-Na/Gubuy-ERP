// Run after building dist, with Playwright and its Chromium browser installed.
// The browser only sees local build artifacts and synthetic responses.
const { chromium } = require('playwright')
const assert = require('node:assert/strict')
const path = require('node:path')
const fs = require('node:fs')

async function run() {
  const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH || undefined })
  try {
    const page = await browser.newPage({
      viewport: { width: Number(process.env.MOBILE_WIDTH || 360), height: 740 },
      isMobile: true, hasTouch: true
    })
    const errors = []
    const writes = []
    page.on('pageerror', error => errors.push(error.message))
    page.setDefaultTimeout(5000)
    const home = 'http://127.0.0.1:5199'
    await page.route('**/*', async route => {
      const request = route.request()
      const url = new URL(request.url())
      const key = url.pathname
      if (url.origin !== home) return route.abort()
      if (request.method() !== 'GET') {
        writes.push(key)
        return route.abort()
      }
      if (key.startsWith('/api/')) {
        let data = []
        if (key.endsWith('/products')) data = Array.from({ length: 12 }, (_, i) => ({
          id: i + 1, name: '测试风管机' + (i + 1), avg_cost: 100, margin_rate: 0.1,
          store_stock: 5, cloud_stock: 0, sample_stock: 0, special_price: 0, category: { name: '风管机' }
        }))
        if (key.endsWith('/attendance-logs')) data = [{ date: new Date().toLocaleDateString('sv-SE'), check_in: '08:00' }]
        if (key.endsWith('/simple')) data = [{ id: 1, name: '测试员工' }]
        if (key.endsWith('/followups')) data = { files: [] }
        if (key.endsWith('/stats')) data = { order_count: 1, total_sales: 100, estimated_comm: 3 }
        return route.fulfill({ json: { code: 200, data } })
      }
      const file = path.resolve('dist', request.isNavigationRequest() ? 'index.html' : key.slice(1))
      if (!file.startsWith(path.resolve('dist') + path.sep) || !fs.existsSync(file)) return route.abort()
      return route.fulfill({ path: file })
    })
    await page.addInitScript(() => {
      localStorage.setItem('erp_token', 'demo-admin')
      localStorage.setItem('erp_username', 'demo')
      localStorage.setItem('pos_token', 'demo.' + btoa(JSON.stringify({ exp: 2147483647 })) + '.demo')
      localStorage.setItem('pos_current_employee', JSON.stringify({ id: 1, name: '测试员工' }))
    })
    const nav = name => page.locator('nav.mobile-tabs:visible').getByText(name, { exact: true }).click()
    const click = name => page.getByText(name, { exact: true }).first().click()
    const overlays = count => page.waitForFunction(n =>
      [...document.querySelectorAll('.el-overlay')].filter(el => el.getClientRects().length).length === n, count)
    async function back(count) {
      await page.evaluate(() => history.back())
      await overlays(count)
    }

    await page.goto(home + '/terminal')
    await click('测试风管机1')
    await nav('库管')
    await page.waitForURL('**/terminal/inventory')
    await nav('订单')
    await overlays(1)
    await back(0)
    assert.equal(page.url(), home + '/terminal')
    await click('立即结算')
    await overlays(1)
    await back(0)
    for (const [label, title] of [['今日待办','今日待办'], ['客户跟进','客户跟进'], ['个人业绩','今日个人业绩']]) {
      await nav('我的')
      await page.locator('.el-drawer:visible').getByText(label, { exact: true }).first().click()
      await page.locator('.el-drawer__header:visible').getByText(title, { exact: true }).waitFor()
      await overlays(1)
      await back(0)
    }
    await nav('我的')
    await click('退出登录')
    await overlays(2)
    await back(1)
    await back(0)
    await nav('库管')
    await page.waitForURL('**/terminal/inventory')
    await nav('收银')
    await page.waitForURL('**/terminal')
    assert.ok(await page.getByText('立即结算', { exact: true }).isEnabled())
    await nav('我的')
    await click('退出登录')
    await click('暂不打卡并退出')
    await page.locator('nav.mobile-tabs').waitFor({ state: 'hidden' })
    assert.equal(await page.evaluate(() => localStorage.getItem('pos_token')), null)

    await page.goto(home + '/admin/products')
    const search = page.getByPlaceholder('搜索商品名称、备注...')
    await search.fill('测试')
    await page.getByText('测试风管机12', { exact: true }).filter({ visible: true }).first().waitFor()
    const pane = page.locator('main > div.overflow-y-auto').first()
    await pane.evaluate(el => { el.scrollTop = 330 })
    await nav('收银')
    await click('测试风管机1')
    await click('去结算')
    await overlays(1)
    await back(0)
    await nav('订单')
    await page.waitForURL('**/admin/orders')
    await nav('商品')
    assert.equal(await search.inputValue(), '测试')
    assert.ok(await pane.evaluate(el => el.scrollTop) > 200)
    await nav('更多')
    await page.locator('[data-back-layer]').waitFor()
    await page.evaluate(() => history.back())
    await page.locator('[data-back-layer]').waitFor({ state: 'hidden' })
    assert.equal(page.url(), home + '/admin/products')
    await nav('更多')
    for (const title of ['员工', '历史操作', '系统设置']) {
      await page.locator('.side-item').getByText(title, { exact: true }).waitFor()
    }
    await page.locator('.side-item').filter({ hasText: '订单' }).first().click()
    await page.waitForURL('**/admin/orders')
    assert.deepEqual(writes, [])
    assert.deepEqual(errors, [])
    console.log('Mobile navigation passed')
  } finally {
    await browser.close()
  }
}
run().catch(error => { console.error(error); process.exitCode = 1 })
