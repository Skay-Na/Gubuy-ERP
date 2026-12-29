export function mobileBack(router, previous) {
  const current = router.currentRoute.value
  const staff = current.name === 'StaffInventory'
  if (typeof previous === 'string' && previous.startsWith(staff ? '/terminal' : '/admin/')) {
    const target = router.resolve(previous)
    if (target.path !== current.path && (staff ? target.name === 'StaffTerminal' : target.name && target.path.startsWith('/admin/'))) {
      return router.back()
    }
  }
  const parents = {
    StaffInventory: '/terminal',
    EngineeringDetail: '/admin/engineering',
    EngineeringExpenses: '/admin/engineering',
    Purchase: '/admin/products',
    InventoryLog: '/admin/products'
  }
  return router.replace(parents[current.name] || '/admin/dashboard')
}
