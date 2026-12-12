// 鉴权 API
import client, { setToken, clearToken, getToken } from './client'
import type { ApiEnvelope } from './client'

export interface LoginResponse {
  token: string
  token_type: string
  user: {
    id: number
    username: string
    nickname: string
    email: string
    roles: string[]
  }
}

export interface Profile {
  id: number
  username: string
  nickname: string
  email: string
  phone: string
  status: string
  roles: string[]
}

export interface MenuPermission {
  id: number
  code: string
  name: string
  type: 'menu'
  parent_id?: number | null
  path: string
  icon: string
  sort_order: number
  children?: MenuPermission[]
}

export async function login(username: string, password: string, proof: Record<string, string> = {}): Promise<LoginResponse> {
  const { data } = await client.post<ApiEnvelope<LoginResponse>>('/auth/login', { username, password, ...proof })
  if (data.code !== 0) throw new Error(data.message)
  setToken(data.data!.token)
  return data.data!
}

export async function getProfile(): Promise<Profile> {
  const { data } = await client.get<ApiEnvelope<Profile>>('/auth/profile')
  if (data.code !== 0) throw new Error(data.message)
  return data.data!
}

// StrictMode 重复运行入口 effect 时，共用同一次校验；完成后不缓存会话结果。
let sessionCheck: { token: string; promise: Promise<Profile> } | null = null

export function verifySession(): Promise<Profile> {
  const token = getToken()
  if (sessionCheck?.token === token) return sessionCheck.promise
  const promise = getProfile().then((profile) => {
    if (profile.status !== 'active') {
      if (getToken() === token) clearToken()
      throw new Error('当前账号不可用，请重新登录')
    }
    return profile
  }).finally(() => {
    if (sessionCheck?.promise === promise) sessionCheck = null
  })
  sessionCheck = { token, promise }
  return promise
}

export async function updateProfile(nickname: string): Promise<{ nickname: string }> {
  const { data } = await client.put<ApiEnvelope<{ nickname: string }>>('/auth/profile', { nickname })
  if (data.code !== 0) throw new Error(data.message)
  return data.data!
}

export async function changePassword(currentPassword: string, newPassword: string): Promise<void> {
  const { data } = await client.put<ApiEnvelope<{ updated: boolean }>>('/auth/password', {
    current_password: currentPassword,
    new_password: newPassword,
  })
  if (data.code !== 0) throw new Error(data.message)
}

export async function getMenus(): Promise<MenuPermission[]> {
  const { data } = await client.get<ApiEnvelope<{ list: MenuPermission[] }>>('/auth/menus')
  if (data.code !== 0) throw new Error(data.message)
  return data.data!.list
}

export async function logout(): Promise<void> {
  try {
    await client.post('/auth/logout')
  } finally {
    clearToken()
  }
}

export { getToken, clearToken }
