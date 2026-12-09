/** A video's (or voice message's) length and size, read from the file before it's uploaded. */
export interface MediaInfo {
  duration?: number
  width?: number
  height?: number
}

export function videoInfo(f: Blob): Promise<MediaInfo> {
  return new Promise((resolve) => {
    const v = document.createElement('video')
    v.preload = 'metadata'
    v.onloadedmetadata = () => {
      URL.revokeObjectURL(v.src)
      resolve({
        duration: Number.isFinite(v.duration) ? v.duration : undefined,
        width: v.videoWidth || undefined,
        height: v.videoHeight || undefined,
      })
    }
    v.onerror = () => resolve({})
    v.src = URL.createObjectURL(f)
  })
}
