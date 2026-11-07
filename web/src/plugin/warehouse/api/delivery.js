import { download, request } from './common'

const base = '/warehouse/delivery'

/** 下载送货单与送货明细 Excel 模板。 */
export const downloadDeliveryTemplate = () => download({ url: `${base}/template`, method: 'get' }, '送货单导入模板.xlsx')

/** 按单号新增或更新，整份文件在同一事务内提交。 */
export const importDelivery = (file) => {
  const data = new FormData()
  data.append('file', file)
  return request({ url: `${base}/import`, method: 'post', data })
}

/** 导出与列表相同的完整筛选和排序结果，不传分页。 */
export const exportDelivery = (params) => download({ url: `${base}/export`, method: 'get', params }, '送货单.xlsx')

/** 导出指定送货单，每张单据单独生成一个工作表。 */
export const exportSelectedDelivery = (ids, filename = '送货单多选导出.xlsx') => download({
  url: `${base}/exportSelected`,
  method: 'post',
  data: { ids }
}, filename)
