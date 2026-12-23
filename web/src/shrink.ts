/** The size with its longer side at most max. */
export function fitWithin(w: number, h: number, max: number): [number, number] {
  const share = Math.min(1, max / Math.max(w, h))
  return [Math.max(1, Math.round(w * share)), Math.max(1, Math.round(h * share))]
}

const side = 2000

/**
 * Makes a phone photo upright and small enough to send quickly. This also
 * turns HEIC into JPEG where the browser can read it. A file the browser
 * cannot open goes as it is, and the server decides.
 */
export async function shrink(file: File): Promise<Blob> {
  let picture: ImageBitmap
  try {
    picture = await createImageBitmap(file, { imageOrientation: 'from-image' })
  } catch {
    return file
  }
  try {
    const [w, h] = fitWithin(picture.width, picture.height, side)
    if (w === picture.width && file.type === 'image/jpeg') return file // compressing twice only loses detail
    const canvas = document.createElement('canvas')
    canvas.width = w
    canvas.height = h
    const c = canvas.getContext('2d')
    if (!c) return file
    c.fillStyle = '#fff' // behind see-through pictures
    c.fillRect(0, 0, w, h)
    c.imageSmoothingQuality = 'high'
    c.drawImage(picture, 0, 0, w, h)
    return await new Promise((done) => canvas.toBlob((b) => done(b ?? file), 'image/jpeg', 0.9))
  } finally {
    picture.close()
  }
}
