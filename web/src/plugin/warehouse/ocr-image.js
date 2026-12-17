import ImageCompress from '@/utils/image'

/** EXIF 方向交给浏览器，手动旋转在压缩前完成，框坐标始终基于落盘图。 */
export async function compressPhoto(file, turns = 0) {
  if (!['image/jpeg', 'image/png', 'image/webp'].includes(file.type) || file.size > 30 * 1024 ** 2) {
    throw new Error('请选择 30 MiB 以内的 JPEG、PNG 或 WebP 图片')
  }
  const image = await createImageBitmap(file)
  try {
    const canvas = document.createElement('canvas')
    const ctx = canvas.getContext('2d')
    const scaler = new ImageCompress(file, 2048)
    for (const limit of [2560, 2048, 1600]) {
      const { width, height } = scaler.dWH(image.width, image.height, limit)
      canvas.width = turns % 2 ? height : width
      canvas.height = turns % 2 ? width : height
      ctx.fillStyle = '#fff'
      ctx.fillRect(0, 0, canvas.width, canvas.height)
      ctx.translate(canvas.width / 2, canvas.height / 2)
      ctx.rotate(turns * Math.PI / 2)
      ctx.drawImage(image, -width / 2, -height / 2, width, height)
      for (const quality of [0.9, 0.8, 0.7]) {
        const blob = await new Promise(resolve => canvas.toBlob(resolve, 'image/jpeg', quality))
        if (blob && blob.size <= 2 * 1024 ** 2) {
          return new File([blob], file.name.replace(/\.[^.]+$/, '') + '.jpg', { type: blob.type })
        }
      }
    }
    throw new Error('无法压缩至 2 MiB，请先裁掉多余背景')
  } finally {
    image.close()
  }
}
