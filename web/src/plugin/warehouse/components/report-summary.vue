<template>
  <section v-if="lines.length" class="warehouse-report-summary">
    <strong v-for="line in lines" :key="line.label">{{ line.label }}：{{ trimDecimal(line.value) }}</strong>
  </section>
</template>
<script setup>
import { computed } from 'vue'
import { trimDecimal } from '../delivery-input'
const props = defineProps({
  summary: { type: Object, default: () => ({}) },
  columns: { type: Array, default: () => [] },
  showAmount: { type: Boolean, default: true }
})
const lines = computed(() => [
  { id: 'amount', label: '全局金额合计', value: props.summary.amount },
  { id: 'amountFloorHalf', label: '金额（向下取整至半元）合计', value: props.summary.amountFloorHalf },
  { id: 'amountXinhuiDengjiaosha', label: '金额（超.8进1）合计', value: props.summary.amountXinhuiDengjiaosha },
  { id: 'amountXinhuiDengjiaoshaInclusive', label: '金额（满.8进1）合计', value: props.summary.amountXinhuiDengjiaoshaInclusive },
  { id: 'quantity', label: '全局数量合计', value: props.summary.quantity },
  { id: 'baseQuantity', label: '全局基本数量合计', value: props.summary.baseQuantity }
].filter((line) => props.columns.includes(line.id) && (line.id !== 'amount' || props.showAmount) && line.value != null))
</script>
<style scoped>
.warehouse-report-summary {
  display: flex;
  flex-wrap: wrap;
  gap: 16px;
  margin: 16px 0;
  color: var(--el-text-color-secondary);
}
</style>
