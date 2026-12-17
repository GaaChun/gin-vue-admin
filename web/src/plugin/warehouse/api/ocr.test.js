import { afterEach, expect, it, vi } from 'vitest'
import { deletePhotos, exportDataset, uploadPhoto } from './ocr'
import service from '@/utils/request'

vi.mock('@/utils/request', () => ({ default: vi.fn() }))
afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetAllMocks()
})

it('streams all annotations or one selection into a single ZIP without a page limit', async () => {
  const pipeTo = vi.fn()
  const writable = {}
  const createWritable = vi.fn(async () => writable)
  vi.stubGlobal('showSaveFilePicker', vi.fn(async () => ({ createWritable })))
  service.mockResolvedValue({ headers: { 'content-type': 'application/zip' }, data: { pipeTo } })
  await exportDataset()
  expect(service).toHaveBeenCalledWith(expect.objectContaining({ url: '/warehouse/ocr/export', responseType: 'stream' }))
  expect(pipeTo).toHaveBeenCalledExactlyOnceWith(writable)
  await exportDataset([3, 9])
  expect(service).toHaveBeenLastCalledWith(expect.objectContaining({ url: '/warehouse/ocr/export?ids=3,9' }))
})

it('uploads a compressed file as multipart data', async () => {
  const file = new File(['jpeg'], '示例.jpg', { type: 'image/jpeg' })
  service.mockResolvedValue({ code: 0, data: { ID: 1 } })
  expect(await uploadPhoto(file)).toEqual({ ID: 1 })
  expect(service.mock.calls[0][0].data.get('file').name).toBe('示例.jpg')
})

it('sends only IDs and the selected revisions for atomic deletion', async () => {
  service.mockResolvedValue({ code: 0, data: null })
  await deletePhotos([{ ID: 1, version: 2, name: 'a.jpg' }, { ID: 3, version: 5 }])
  expect(service).toHaveBeenCalledWith(expect.objectContaining({
    url: '/warehouse/ocr/delete',
    method: 'delete',
    data: { items: [{ id: 1, version: 2 }, { id: 3, version: 5 }] }
  }))
})
