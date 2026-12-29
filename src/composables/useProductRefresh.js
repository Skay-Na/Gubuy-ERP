import { onMounted } from 'vue'
import { onReturn } from '../router/onReturn'

export function useProductRefresh(fetchCategories, fetchProducts) {
  function refresh() {
    fetchCategories()
    fetchProducts()
  }

  onMounted(refresh)
  onReturn(refresh)
}
