import { shallowRef } from 'vue'

// Keep list highlighting independent from tables' checkbox selection and editor state.
export function useToggleTableRow() {
  const selectedRow = shallowRef(null)

  function rowClassName({ row }) {
    return selectedRow.value === row ? 'current-row' : ''
  }

  function toggleRow(row, column, event) {
    if (event?.target?.closest?.('a, button, input, select, textarea, label, [role="button"], [role="checkbox"], [aria-haspopup], [contenteditable], .el-table__expand-icon, .el-checkbox, .el-radio, .el-select, .el-input, .el-switch, .el-cascader, .el-popover__reference')) return
    selectedRow.value = selectedRow.value === row ? null : row
  }

  return { rowClassName, toggleRow }
}
