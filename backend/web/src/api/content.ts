import client from './client'
import type { ApiEnvelope, PageResult } from './client'

export type ContentType = 'blog' | 'knowledge' | 'legal' | 'page'
export type ContentStatus = 'draft' | 'published' | 'disabled'

export interface ContentEntry {
  id: number
  type: ContentType
  locale: string
  slug: string
  title: string
  excerpt: string
  body: string
  cover_image: string
  icon: string
  author: string
  seo_title: string
  seo_description: string
  status: ContentStatus
  published_at?: string | null
  sort_order: number
  created_at?: string
  updated_at?: string
}

export interface ContentListParams {
  page?: number
  size?: number
  type?: ContentType
  locale?: string
  status?: ContentStatus
  q?: string
}

function dataOf<T>(response: { data: ApiEnvelope<T> }): T {
  if (response.data.code !== 0 || !response.data.data) throw new Error(response.data.message)
  return response.data.data
}

export async function listContent(params: ContentListParams): Promise<PageResult<ContentEntry>> {
  return dataOf(await client.get<ApiEnvelope<PageResult<ContentEntry>>>('/content', { params }))
}

export async function getContent(id: number): Promise<ContentEntry> {
  return dataOf(await client.get<ApiEnvelope<ContentEntry>>(`/content/${id}`))
}

export async function createContent(body: Partial<ContentEntry>): Promise<ContentEntry> {
  return dataOf(await client.post<ApiEnvelope<ContentEntry>>('/content', body))
}

export async function updateContent(id: number, body: Partial<ContentEntry>): Promise<ContentEntry> {
  return dataOf(await client.put<ApiEnvelope<ContentEntry>>(`/content/${id}`, body))
}

export async function deleteContent(id: number): Promise<void> {
  dataOf(await client.delete<ApiEnvelope<{ deleted: boolean }>>(`/content/${id}`))
}
