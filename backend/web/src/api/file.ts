// 文件选择器 API
import client from './client'
import type { ApiEnvelope, PageResult } from './client'

export interface FileURLSettings {
  file_public_path: string
  file_public_url: string
  oss_bucket: string
  oss_public_url: string
  cdn_public_url: string
}

export interface FSEntry {
  name: string
  is_dir: boolean
  size: number
  mod_time: number
  extension?: string
  mime_type?: string
  url?: string
  storage_uri?: string
}

export interface BrowseResult {
  path: string
  entries: FSEntry[]
}

export interface FileAsset {
  id: number
  path: string
  name: string
  extension: string
  mime_type: string
  size: number
  url: string
  storage_uri: string
  uploader_id?: number
  uploader: string
  tags?: string
  created_at: number
}

export const browse = async (path = '.'): Promise<BrowseResult> => {
  const { data } = await client.get<ApiEnvelope<BrowseResult>>('/files/browse', { params: { path } })
  if (data.code !== 0) throw new Error(data.message)
  return data.data!
}

export const uploadFile = async (dir: string, file: File): Promise<FileAsset> => {
  const form = new FormData()
  form.append('file', file)
  const { data } = await client.post<ApiEnvelope<FileAsset>>('/files/upload', form, {
    params: { dir },
    headers: { 'Content-Type': 'multipart/form-data' },
  })
  if (data.code !== 0) throw new Error(data.message)
  return data.data!
}

export const listFiles = (p: { page?: number; size?: number; q?: string; ext?: string } = {}) =>
  paged<FileAsset>('/files', p)

export const getFileSettings = async (): Promise<FileURLSettings> => {
  const { data } = await client.get<ApiEnvelope<FileURLSettings>>('/files/settings')
  if (data.code !== 0) throw new Error(data.message)
  return data.data!
}

// Public URL mappings contain no credentials and are needed by every admin page
// that renders persistent local://, oss:// or cdn:// media references.
export const getPublicFileSettings = async (): Promise<FileURLSettings> => {
  const { data } = await client.get<ApiEnvelope<FileURLSettings>>('/public/file-urls')
  if (data.code !== 0) throw new Error(data.message)
  return data.data!
}

export const updateFileSettings = async (settings: FileURLSettings): Promise<FileURLSettings> => {
  const { data } = await client.put<ApiEnvelope<FileURLSettings>>('/files/settings', settings)
  if (data.code !== 0) throw new Error(data.message)
  return data.data!
}

export const deleteFile = (id: number) => del(`/files/${id}`)

export const mkdir = async (path: string, name: string): Promise<void> => {
  const { data } = await client.post<ApiEnvelope<{ path: string; created: boolean }>>(
    '/files/mkdir',
    null,
    { params: { path, name } },
  )
  if (data.code !== 0) throw new Error(data.message)
}

async function fileOperation(operation: 'copy' | 'move', source: string, destination: string): Promise<string> {
  const { data } = await client.post<ApiEnvelope<{ path: string }>>(`/files/${operation}`, {
    source,
    destination,
  })
  if (data.code !== 0) throw new Error(data.message)
  return data.data!.path
}

export const copyEntry = (source: string, destination: string) => fileOperation('copy', source, destination)

export const moveEntry = (source: string, destination: string) => fileOperation('move', source, destination)

export const deleteEntry = async (path: string): Promise<void> => {
  const { data } = await client.delete<ApiEnvelope<{ deleted: boolean }>>('/files', { params: { path } })
  if (data.code !== 0) throw new Error(data.message)
}

// ===== helpers =====
async function paged<T>(path: string, params: Record<string, unknown>): Promise<PageResult<T>> {
  const { data } = await client.get<ApiEnvelope<PageResult<T>>>(path, { params })
  if (data.code !== 0) throw new Error(data.message)
  return data.data!
}
async function del(path: string): Promise<void> {
  const { data } = await client.delete<ApiEnvelope<{ deleted: boolean }>>(path)
  if (data.code !== 0) throw new Error(data.message)
}
