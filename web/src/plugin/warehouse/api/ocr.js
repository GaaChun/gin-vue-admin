import service from '@/utils/request'
import { download, request, unwrap } from './common'

const base = '/warehouse/ocr'

/** 标注照片列表、详情与版本化保存。 */
export const listPhotos = params => request({ url: base + '/list', params })
export const readPhoto = id => request({ url: base + '/detail', params: { id } })
export const savePhoto = data => request({ url: base + '/save', method: 'put', data })

export function uploadPhoto(file) {
  const data = new FormData()
  data.append('file', file)
  return request({ url: base + '/upload', method: 'post', data, donNotShowLoading: true })
}

/** 私有桶的图片经 JWT、Casbin 验权后读取。 */
export async function photoURL(id, preview = false) {
  const { data } = await service({ url: base + '/image', params: { id, preview }, responseType: 'blob' })
  if (data.type.includes('json')) unwrap(JSON.parse(await data.text()))
  return URL.createObjectURL(data)
}

/** 优先将认证响应流直接写入文件。同源旧浏览器使用 GVA 登录 Cookie 下载。 */
export async function exportDataset(ids = []) {
  const url = base + '/export' + (ids.length ? '?ids=' + ids.join(',') : '')
  const filename = 'ocr-dataset.zip'
  if (window.showSaveFilePicker) {
    const handle = await window.showSaveFilePicker({ suggestedName: filename })
    const res = await service({ url, adapter: 'fetch', responseType: 'stream', donNotShowLoading: true })
    if (res.headers['content-type']?.includes('json')) unwrap(await new Response(res.data).json())
    await res.data.pipeTo(await handle.createWritable())
    return
  }
  const href = new URL(import.meta.env.VITE_BASE_API + url, location.origin)
  if (href.origin !== location.origin) return download({ url }, filename)
  const link = document.createElement('a')
  link.href = href.href
  link.target = '_blank'
  link.rel = 'noopener'
  link.click()
}

export const listNotes = params => request({ url: '/warehouse/delivery/list', params })
export const noteDetail = id => request({ url: '/warehouse/delivery/detail', params: { id } })

/** 单张与批量软删除共用同一事务，提交列表读取时的版本。 */
export const deletePhotos = photos => request({
  url: base + '/delete',
  method: 'delete',
  data: { items: photos.map(({ ID, version }) => ({ id: ID, version })) }
})
