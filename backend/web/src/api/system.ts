// 系统管理 API：用户 / 角色 / 权限 / 操作日志
import client from './client'
import type { ApiEnvelope, PageResult } from './client'

export interface Role {
  id: number
  code: string
  name: string
  description: string
  status: string
  permissions?: Permission[]
}

export interface Permission {
  id: number
  code: string
  name: string
  type: string
  parent_id?: number | null
  path: string
  icon: string
  method: string
  sort_order: number
  status: string
  children?: Permission[]
}

export interface User {
  id: number
  username: string
  nickname: string
  email: string
  phone: string
  status: string
  last_login_at?: number
  last_login_ip?: string
  roles?: Role[]
}

export interface Salesperson {
  id: number
  name: string
  position: string
  phone: string
  whatsapp: string
  email: string
  address: string
  avatar: string
  languages: string[]
  enabled: boolean
  is_default: boolean
  sort_order: number
  remark: string
  created_at?: string
  updated_at?: string
}

export interface OperationLog {
  id: number
  user_id?: number
  username: string
  method: string
  path: string
  status_code: number
  ip: string
  user_agent: string
  request_summary: string
  response_summary: string
  latency_ms: number
  created_at: string | number
}

export interface OperationLogSettings {
  enabled: boolean
}

// ===== Users =====
export interface UserListParams {
  page?: number
  size?: number
  q?: string
  status?: string
}

export const listUsers = (p: UserListParams = {}) =>
  paged<User>('/system/users', p)
export const createUser = (b: Partial<User> & { password?: string; role_ids?: number[]; roles?: string[] }) =>
  post<User>('/system/users', b)
export const updateUser = (id: number, b: Partial<User> & { password?: string; role_ids?: number[] }) =>
  put<User>(`/system/users/${id}`, b)
export const deleteUser = (id: number) => del(`/system/users/${id}`)

// ===== Salespeople =====
export interface SalespersonListParams {
  page?: number
  size?: number
  q?: string
  enabled?: boolean
}

export interface I18nLanguage {
  code: string
  name: string
  native_name: string
  enabled: boolean
  is_default: boolean
  sort_order: number
}

export interface I18nSettings {
  languages: I18nLanguage[]
}

export type EmailProvider = 'resend' | 'smtp' | 'quguo'

export interface EmailSettings {
  provider: EmailProvider
  mailbox_id?: number
  relayme_api_url?: string
  relayme_key_id?: string
  relayme_secret?: string
  relayme_secret_configured?: boolean
  from_email: string
  from_name: string
  resend_api_key?: string
  resend_api_key_configured: boolean
  resend_webhook_secret?: string
  resend_webhook_configured: boolean
  smtp_host: string
  smtp_port: number
  smtp_username: string
  smtp_password?: string
  smtp_password_configured: boolean
  smtp_encryption: 'tls' | 'starttls' | 'none'
  smtp_skip_tls_verify: boolean
}

export type AIWireAPI = 'responses' | 'chat'

export interface AISettings {
  ai_api_key?: string
  ai_api_key_configured: boolean
  ai_base_url: string
  ai_model: string
  ai_wire_api: AIWireAPI
  ai_timeout_seconds: number
  ai_enabled: boolean
}

export interface SiteSettings {
  homepage_metrics: HomepageMetric[]
  site_name: string
  public_url: string
  wholesale_moq: number
  currency: string
  gallery_images: GalleryImage[]
  gallery_videos: GalleryVideo[]
  gallery_images_enabled: boolean
  gallery_videos_enabled: boolean
  social_links: SocialLinks
}

export interface HomepageMetric {
  icon: 'experience' | 'moq' | 'brands' | 'staff' | 'machines' | 'output'
  translations: { locale: string; value: string; label: string }[]
}

export interface SecuritySettings {
  mode: 'off' | 'image' | 'recaptcha_v2' | 'recaptcha_v3'
  v2_site_key: string
  v2_secret_key?: string
  v2_secret_configured: boolean
  v3_site_key: string
  v3_secret_key?: string
  v3_secret_configured: boolean
  v3_threshold: number
}

export interface RobotChannelSettings {
  enabled: boolean
  webhook_url?: string
  webhook_configured: boolean
  signing_secret?: string
  signing_secret_configured: boolean
}

export interface NotificationSettings {
  admin_url: string
  feishu: RobotChannelSettings
  wecom: RobotChannelSettings
  dingtalk: RobotChannelSettings
}

export interface SocialLinks { tiktok: string; facebook: string; youtube: string; linkedin: string }

export interface GalleryImage { url: string; alt: string }
export interface GalleryVideo { url: string; poster: string; title: string }

export const getI18nSettings = () => get<I18nSettings>('/system/i18n')
export const updateI18nSettings = (body: I18nSettings) => put<I18nSettings>('/system/i18n', body)
export const getEmailSettings = () => get<EmailSettings>('/system/email-settings')
export const updateEmailSettings = (body: EmailSettings) => put<EmailSettings>('/system/email-settings', body)
export const sendTestEmail = (to: string) => post<{ sent: boolean; to: string }>('/system/email-settings/test', { to })
export const getAISettings = () => get<AISettings>('/system/ai-settings')
export const updateAISettings = (body: AISettings) => put<AISettings>('/system/ai-settings', body)
export const getSiteSettings = () => get<SiteSettings>('/system/site-settings')
export const updateSiteSettings = (body: SiteSettings) => put<SiteSettings>('/system/site-settings', body)
export const getSecuritySettings = () => get<SecuritySettings>('/system/security-settings')
export const updateSecuritySettings = (body: SecuritySettings) => put<SecuritySettings>('/system/security-settings', body)
export const getNotificationSettings = () => get<NotificationSettings>('/system/notification-settings')
export const updateNotificationSettings = (body: NotificationSettings) => put<NotificationSettings>('/system/notification-settings', body)
export const sendTestRobotNotification = (platform: 'feishu' | 'wecom' | 'dingtalk') => post<{ sent: boolean; platform: string }>('/system/notification-settings/test', { platform })
export const listSalespeople = (p: SalespersonListParams = {}) =>
  paged<Salesperson>('/system/salespeople', p)
export const getSalesperson = (id: number) => get<Salesperson>(`/system/salespeople/${id}`)
export const createSalesperson = (b: Omit<Partial<Salesperson>, 'id'> & { name: string }) =>
  post<Salesperson>('/system/salespeople', b)
export const updateSalesperson = (id: number, b: Omit<Partial<Salesperson>, 'id'> & { name: string }) =>
  put<Salesperson>(`/system/salespeople/${id}`, b)
export const deleteSalesperson = (id: number) => del(`/system/salespeople/${id}`)
export const getDefaultSalesperson = () => get<Salesperson>('/system/default-salesperson')
export const setDefaultSalesperson = (salesperson_id: number) => put<Salesperson>('/system/default-salesperson', { salesperson_id })

// ===== Roles =====
export interface RoleListParams {
  page?: number
  size?: number
  q?: string
  status?: string
}
export const listRoles = (p: RoleListParams = {}) => paged<Role>('/system/roles', p)
export const listAllRoles = async () => {
  const r = await listRoles({ size: 200 })
  return r.list
}
export const createRole = (b: Partial<Role> & { permission_ids?: number[] }) =>
  post<Role>('/system/roles', b)
export const updateRole = (id: number, b: Partial<Role> & { permission_ids?: number[] }) =>
  put<Role>(`/system/roles/${id}`, b)
export const deleteRole = (id: number) => del(`/system/roles/${id}`)

// ===== Permissions =====
export const listPermissions = async (flat = false) => {
  const { data } = await client.get<ApiEnvelope<{ list: Permission[] }>>('/system/permissions', {
    params: flat ? { flat: 'true' } : {},
  })
  if (data.code !== 0) throw new Error(data.message)
  return data.data!.list
}
export const createPermission = (b: Partial<Permission>) =>
  post<Permission>('/system/permissions', b)
export const updatePermission = (id: number, b: Partial<Permission>) =>
  put<Permission>(`/system/permissions/${id}`, b)
export const reorderPermissions = (positions: Array<{ id: number; parent_id: number | null; sort_order: number }>) =>
  put<{ updated: number }>('/system/permissions/reorder', positions)
export const deletePermission = (id: number) => del(`/system/permissions/${id}`)

// ===== Operation Logs =====
export interface LogListParams {
  page?: number
  size?: number
  username?: string
  method?: string
  path?: string
  status_code?: string
  start?: string
  end?: string
}
export const listLogs = (p: LogListParams = {}) => paged<OperationLog>('/system/logs', p)
export const getLog = (id: number) => get<OperationLog>(`/system/logs/${id}`)
export const getOperationLogSettings = () => get<OperationLogSettings>('/system/logs/settings')
export const updateOperationLogSettings = (enabled: boolean) =>
  put<OperationLogSettings>('/system/logs/settings', { enabled })

// ===== helpers =====
async function paged<T>(path: string, params: Record<string, unknown> | object): Promise<PageResult<T>> {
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
async function del(path: string): Promise<void> {
  const { data } = await client.delete<ApiEnvelope<{ deleted: boolean }>>(path)
  if (data.code !== 0) throw new Error(data.message)
}
