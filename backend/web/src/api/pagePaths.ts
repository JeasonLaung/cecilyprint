import client from './client'
import type { ApiEnvelope } from './client'

export type PageKind = 'product' | 'category' | 'blog' | 'knowledge'
export interface PagePathItem {
  kind: PageKind
  entity_id: number
  locale: 'en' | 'es'
  title: string
  status: string
  default_path: string
  path: string
}

export async function listPagePaths(): Promise<PagePathItem[]> {
  const response = await client.get<ApiEnvelope<{ list: PagePathItem[] }>>('/page-paths')
  return response.data.data?.list ?? []
}

export async function savePagePath(item: Pick<PagePathItem, 'kind' | 'entity_id' | 'locale' | 'path'>): Promise<void> {
  await client.put('/page-paths', item)
}
