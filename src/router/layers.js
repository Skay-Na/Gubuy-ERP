// A single same-URL entry protects a stack of dialogs, including direct links.
// Keep Vue Router's position and back fields intact. Never call a business action.
let armed = false
let draining = false
let pending
let url
const selector = '.el-overlay, [data-back-layer]'

function topLayer() {
  const layers = [...document.querySelectorAll(selector)]
    .filter(el => !el.matches('[class*="-leave-active"]') && !el.closest('[inert]') && el.getClientRects().length)
  return layers.sort((a, b) => (parseInt(getComputedStyle(a).zIndex) || 0)
    - (parseInt(getComputedStyle(b).zIndex) || 0)).pop()
}

function sync() {
  if (draining) return
  const layer = topLayer()
  if (layer && !armed && (innerWidth < 768 || navigator.maxTouchPoints > 0 || layer.querySelector('[data-back-close]'))) {
    url = location.href
    history.pushState({ ...history.state, erpLayer: true }, '', url)
    armed = true
  } else if (!layer && armed && history.state?.erpLayer) {
    draining = true
    history.back()
  }
}

export function afterLayerClose(action) {
  if (armed || draining) pending = action
  else action()
}

export function installLayers(router) {
  window.addEventListener('popstate', event => {
    if (!armed || location.href !== url) return
    event.stopImmediatePropagation()
    armed = false
    if (draining) {
      draining = false
      const action = pending
      pending = undefined
      action?.()
    } else {
      const layer = topLayer()
      const close = layer?.querySelector('[data-back-close], .el-message-box__headerbtn, .el-dialog__headerbtn, .el-drawer__close-btn')
      if (close) close.click()
      else if (layer?.hasAttribute('data-back-layer')) layer.click()
      else document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', code: 'Escape', bubbles: true }))
    }
    requestAnimationFrame(sync)
  }, true)
  router.afterEach((to, from, failure) => {
    if (failure || to.fullPath === from.fullPath) return
    armed = !!history.state?.erpLayer
    url = location.href
    requestAnimationFrame(sync)
  })
  if (history.state?.erpLayer) {
    armed = true
    url = location.href
  }
  new MutationObserver(records => {
    // Product grids and timers also mutate the DOM. Only inspect overlay changes.
    const changed = records.some(record => {
      if (record.type === 'attributes') return record.target.matches(selector)
      return [...record.addedNodes, ...record.removedNodes].some(node =>
        node.nodeType === 1 && (node.matches(selector) || node.querySelector(selector)))
    })
    if (changed) sync()
  }).observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ['style', 'class'] })
}
