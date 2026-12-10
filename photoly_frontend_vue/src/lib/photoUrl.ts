import { useAuthStore } from '@/stores/auth'

/**
 * Image endpoints take the session token in the path, since `<img>` can't send headers.
 *
 * Pass the photo's `contentVersion` when it is known: the server then lets the browser
 * keep the file for good, because a replaced photo gets a new version and so a new URL.
 * Without it the browser keeps a copy but checks it with the server on each use.
 */
export function photoUrl(
  photoId: number,
  kind: 'render' | 'renderThumbnail' | 'renderV' | 'renderLive' = 'render',
  contentVersion?: number,
) {
  // Bypass cached legacy thumbnails that ignored EXIF orientation.
  const revision = kind === 'renderThumbnail' ? '&thumbnailVersion=3' : ''
  const version = contentVersion == null ? '' : `&contentVersion=${contentVersion}`
  return `${import.meta.env.VITE_APP_BASE_URL}/photo/${kind}/${useAuthStore().token}?photoId=${photoId}${revision}${version}`
}
