import { beforeEach, expect, it } from 'vitest'
import { useAuthStore } from '@/stores/auth'
import { photoUrl } from '../photoUrl'

beforeEach(() => useAuthStore().setToken('url-token'))

it('names the content version only when it is known', () => {
  const base = `${import.meta.env.VITE_APP_BASE_URL}/photo`
  expect(photoUrl(7)).toBe(`${base}/render/url-token?photoId=7`)
  expect(photoUrl(7, 'render', 3)).toBe(`${base}/render/url-token?photoId=7&contentVersion=3`)
  expect(photoUrl(7, 'renderThumbnail', 1)).toBe(
    `${base}/renderThumbnail/url-token?photoId=7&thumbnailVersion=3&contentVersion=1`,
  )
  expect(photoUrl(7, 'renderThumbnail')).toBe(
    `${base}/renderThumbnail/url-token?photoId=7&thumbnailVersion=3`,
  )
})
