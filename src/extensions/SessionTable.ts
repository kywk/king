import { defineComponent, h, type Component } from 'vue'
import { KTableData } from '@kong/kongponents'
import { session, pageSizes } from './session'

// EntityBaseTable resolves KTableData by name. Keep Kong's columns and slots,
// but start pagination from the authenticated preference, not localStorage.
export default defineComponent({
  inheritAttrs: false,
  setup(_, { attrs, slots }) {
    return () => {
      const pageSize = session.value?.pageSize
      return h(KTableData as Component, {
        ...attrs,
        key: pageSize,
        'cache-identifier': `${attrs['cache-identifier']}:${pageSize}`,
        'initial-fetcher-params': { ...attrs['initial-fetcher-params'] as object, pageSize, sortColumnOrder: 'asc' },
        'table-preferences': { ...attrs['table-preferences'] as object, pageSize },
        'pagination-attributes': { ...attrs['pagination-attributes'] as object, pageSizes },
      }, slots)
    }
  },
})
