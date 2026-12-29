import { onActivated } from 'vue'

// KeepAlive also activates on initial mount. Existing mounted hooks load that visit.
export function onReturn(refresh) {
  let visited = false
  onActivated(() => {
    if (visited) refresh()
    visited = true
  })
}
