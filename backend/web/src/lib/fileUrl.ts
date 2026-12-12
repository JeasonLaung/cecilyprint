import type { FileURLSettings } from '../api/file'

let settings: FileURLSettings = { file_public_path: '/static/files', file_public_url: '', oss_bucket: '', oss_public_url: '', cdn_public_url: '' }

export function configureFileURLs(value?: FileURLSettings) { if (value) settings = value }

const join = (base: string, key: string) => `${base}/${key.replace(/^\/+/, '')}`

// Local files in the admin UI use the permanent same-origin compatibility
// route, so previews keep working while a public domain or CDN is being set up.
export function adminFilePreviewURL(storageURI?: string, publicURL?: string): string {
  const value = storageURI?.trim() || ''
  if (value.toLowerCase().startsWith('local://')) {
    const key = value.slice('local://'.length).replace(/^\/+/, '')
    return join('/static/files', key.split('/').map(encodeURIComponent).join('/'))
  }
  return publicURL || publicFileURL(value)
}

// Resolve persistent media references for previews without changing form values.
export function publicFileURL(value?: string): string {
  if (!value) return ''
  const publicPath = `/${(settings.file_public_path || '/static/files').replace(/^\/+|\/+$/g, '')}`
  const localBase = (settings.file_public_url || '/static/files').replace(/\/$/, '')
  const ossBase = (settings.oss_public_url || '').replace(/\/$/, '')
  const cdnBase = (settings.cdn_public_url || '').replace(/\/$/, '')
  const ossBucket = settings.oss_bucket || ''
  if (value.toLowerCase().startsWith('local://')) return join(localBase, value.slice('local://'.length))
  if (value === '/static/files' || value.startsWith('/static/files/')) return `${localBase}${value.slice('/static/files'.length)}`
  if (value === publicPath || value.startsWith(`${publicPath}/`)) return `${localBase}${value.slice(publicPath.length)}`
  if (value.toLowerCase().startsWith('cdn://') && cdnBase) return join(cdnBase, value.slice('cdn://'.length))
  if (value.toLowerCase().startsWith('oss://') && ossBase) {
    let key = value.slice('oss://'.length)
    if (ossBucket && key.startsWith(`${ossBucket}/`)) key = key.slice(ossBucket.length + 1)
    if (key) return join(ossBase, key)
  }
  return value
}
