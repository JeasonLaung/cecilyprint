// axios 全局客户端：自动携带 JWT，并为数据库写操作统一提供结果提示
import axios from 'axios'
import type { AxiosError, InternalAxiosRequestConfig } from 'axios'
import { queueAdminMessage } from './message'

export const TOKEN_KEY = 'iw_admin_token'

export function getToken(): string {
  return localStorage.getItem(TOKEN_KEY) || ''
}

export function setToken(t: string) {
  localStorage.setItem(TOKEN_KEY, t)
}

export function clearToken() {
  localStorage.removeItem(TOKEN_KEY)
  window.dispatchEvent(new Event('iw-auth-changed'))
}

// 统一响应体
export interface ApiEnvelope<T = unknown> {
  code: number
  message: string
  data?: T
}

export interface PageResult<T> {
  list: T[]
  total: number
  page: number
  size: number
}

const client = axios.create({
  baseURL: '/api',
  timeout: 30000,
})

client.interceptors.request.use((cfg: InternalAxiosRequestConfig) => {
  const tok = getToken()
  if (tok) {
    cfg.headers = cfg.headers || {}
    cfg.headers.Authorization = `Bearer ${tok}`
  }
  return cfg
})

function isMutationRequest(config?: InternalAxiosRequestConfig) {
  const method = config?.method?.toLowerCase()
  if (!method || ['get', 'head', 'options'].includes(method)) return false
  // 登录和退出是会话操作，不属于后台数据变更。
  return !config?.url?.startsWith('/auth/')
}

function suppressSuccessMessage(config?: InternalAxiosRequestConfig) {
  return config?.headers?.['X-Admin-Silent-Success'] === 'true'
}

function mutationSuccessMessage(config: InternalAxiosRequestConfig, backendMessage?: string) {
  if (backendMessage && !['ok', 'created', 'success'].includes(backendMessage.toLowerCase())) {
    return backendMessage
  }
  switch (config.method?.toLowerCase()) {
    case 'delete': return '删除成功'
    case 'put':
    case 'patch': return '保存成功'
    case 'post': return backendMessage?.toLowerCase() === 'created' ? '新增成功' : '操作成功'
    default: return '操作成功'
  }
}

client.interceptors.response.use(
  (resp) => {
    const envelope = resp.data as ApiEnvelope | undefined
    if (envelope && typeof envelope.code === 'number' && envelope.code !== 0) {
      const errorMessage = envelope.message || '操作失败，请稍后重试'
      queueAdminMessage('error', errorMessage)
      return Promise.reject(new Error(errorMessage))
    }

    const reportsFailure = envelope?.data !== null
      && typeof envelope?.data === 'object'
      && 'success' in envelope.data
      && envelope.data.success === false
    if (isMutationRequest(resp.config) && !reportsFailure && !suppressSuccessMessage(resp.config)) {
      queueAdminMessage('success', mutationSuccessMessage(resp.config, envelope?.message))
    }
    return resp
  },
  (err: AxiosError<ApiEnvelope>) => {
    const backendMessage = err.response?.data?.message
    const errorMessage = backendMessage || err.message || '请求失败，请稍后重试'

    if (err.response?.status === 401 && err.config?.url !== '/auth/login') {
      const token = getToken()
      // 同一会话只处理一次，旧请求的 401 也不能清除重新登录后的 token。
      if (token && err.config?.headers.Authorization === `Bearer ${token}`) {
        clearToken()
        queueAdminMessage('error', '登录已过期，请重新登录')
      }
      err.message = '登录已过期，请重新登录'
      return Promise.reject(err)
    }

    // 页面未自行展示时，统一兜底后端返回的具体错误信息。
    queueAdminMessage('error', errorMessage)
    err.message = errorMessage
    return Promise.reject(err)
  },
)

export default client
