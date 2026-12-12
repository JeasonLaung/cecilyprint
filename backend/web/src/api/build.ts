// 构建发布 API
import client, { getToken } from './client'
import type { ApiEnvelope, PageResult } from './client'

export interface BuildRecord {
  id: number
  version: string
  source_type: string
  source_ref: string
  status: string
  log_path: string
  release_dir: string
  operator_id?: number
  operator: string
  started_at?: number
  finished_at?: number
  error?: string
  created_at: number
}

export interface BuildConfig {
 frontend_mode: "server" | "cloudflare"
 cloudflare_project_name: string
 cloudflare_webhook_url?: string
 cloudflare_notification_secret?: string
 cloudflare_webhook_configured: boolean
 cloudflare_notification_configured: boolean
 cloudflare_notification_path: string
  build_frontend_dir: string
  build_astro_dist: string
  build_admin_dir: string
  build_admin_dist: string
  build_release_dir: string
  deploy_frontend_dir: string
  deploy_admin_dir: string
  npm_path: string
  node_path: string
}

export interface BuildSchedule {
  enabled: boolean
  hour: number
  minute: number
  target: 'frontend' | 'admin'
  timezone: string
  next_run_at?: number
}

export const listBuilds = (p: { page?: number; size?: number; status?: string } = {}) =>
  paged<BuildRecord>('/build/records', p)

export const getBuild = (id: number) => get<BuildRecord>(`/build/records/${id}`)

export const deleteBuild = (id: number) => del<{ deleted: boolean }>(`/build/records/${id}`)

export const triggerBuild = (target: 'frontend' | 'admin') =>
  post<BuildRecord>('/build/trigger', { target })

export const stopBuild = (id: number) => post<BuildRecord>(`/build/stop/${id}`, {})

export const rollback = (id: number) => post<BuildRecord>(`/build/rollback/${id}`, {})

export const getBuildConfig = () => get<BuildConfig>('/build/config')

export const updateBuildConfig = (b: Partial<BuildConfig>) =>
  put<{ updated: boolean }>('/build/config', b)

export const getBuildSchedule = () => get<BuildSchedule>('/build/schedule')

export const updateBuildSchedule = (schedule: Pick<BuildSchedule, 'enabled' | 'hour' | 'minute' | 'target'>) =>
  put<BuildSchedule>('/build/schedule', schedule)

// SSE：返回 EventSource；调用方自行 addEventListener
export const streamBuildLogsURL = (version: string) =>
  `/api/build/logs/${version}`

export async function streamBuildLogs(version: string, signal: AbortSignal, onLine: (line: string) => void) {
  const response = await fetch(streamBuildLogsURL(encodeURIComponent(version)), {
    headers: { Authorization: `Bearer ${getToken()}` },
    signal,
  })
  if (!response.ok || !response.body) throw new Error('无法读取构建日志')
  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  let pending = ''
  while (true) {
    const { done, value } = await reader.read()
    pending += decoder.decode(value, { stream: !done })
    const events = pending.split(/\r?\n\r?\n/)
    pending = events.pop() || ''
    for (const event of events) {
      if (/^event:\s*end/m.test(event)) return
      for (const match of event.matchAll(/^data:\s?(.*)$/gm)) onLine(match[1])
    }
    if (done) return
  }
}

// ===== helpers =====
async function paged<T>(path: string, params: Record<string, unknown>): Promise<PageResult<T>> {
  const { data } = await client.get<ApiEnvelope<PageResult<T>>>(path, { params })
  if (data.code !== 0) throw new Error(data.message)
  return data.data!
}
async function get<T>(path: string): Promise<T> {
  const { data } = await client.get<ApiEnvelope<T>>(path)
  if (data.code !== 0) throw new Error(data.message)
  return data.data!
}
async function post<T>(path: string, body: unknown): Promise<T> {
  const { data } = await client.post<ApiEnvelope<T>>(path, body)
  if (data.code !== 0) throw new Error(data.message)
  return data.data!
}
async function put<T>(path: string, body: unknown): Promise<T> {
  const { data } = await client.put<ApiEnvelope<T>>(path, body)
  if (data.code !== 0) throw new Error(data.message)
  return data.data!
}
async function del<T>(path: string): Promise<T> {
  const { data } = await client.delete<ApiEnvelope<T>>(path)
  if (data.code !== 0) throw new Error(data.message)
  return data.data!
}
