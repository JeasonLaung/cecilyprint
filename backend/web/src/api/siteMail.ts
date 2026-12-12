import client, { type ApiEnvelope } from './client'

export interface SiteMailbox {
  id: number; name: string; email: string; from_name: string; provider: 'smtp' | 'resend' | 'quguo'; enabled: boolean
  smtp_host: string; smtp_port: number; smtp_username: string; smtp_encryption: 'tls' | 'starttls' | 'none'
  smtp_skip_tls_verify: boolean; smtp_password_configured: boolean; resend_api_key_configured: boolean; user_ids?: number[]
  imap_host: string; imap_port: number; imap_username: string; imap_encryption: 'tls' | 'starttls'; imap_cert_sha256: string
  imap_password_configured: boolean; relayme_key_id: string | null; relayme_secret_configured: boolean; relayme_api_url: string
}
export interface EmailContact { id: number; name: string; email: string; notes: string }
export interface RecentContact { email: string; name: string; last_used: string }
const dataOf = <T,>(response: { data: ApiEnvelope<T> }): T => { if (response.data.code !== 0 || !response.data.data) throw new Error(response.data.message); return response.data.data }
export const listSiteMailboxes = () => client.get<ApiEnvelope<{list: SiteMailbox[]}>>('/email/mailboxes').then(dataOf)
export const saveSiteMailbox = (value: Partial<SiteMailbox> & {smtp_password?: string; resend_api_key?: string; imap_password?: string; relayme_secret?: string}) => (value.id ? client.put<ApiEnvelope<SiteMailbox>>(`/email/mailboxes/${value.id}`, value) : client.post<ApiEnvelope<SiteMailbox>>('/email/mailboxes', value)).then(dataOf)
export const bindSiteMailbox = (id: number, user_ids: number[]) => client.put(`/email/mailboxes/${id}/bindings`, {user_ids})
export const deleteSiteMailbox = (id: number) => client.delete(`/email/mailboxes/${id}`)
export const testSiteMailbox = (id: number, to: string) => client.post<ApiEnvelope<{accepted: boolean; submission_id: string}>>(`/email/mailboxes/${id}/test-send`, {to}).then(dataOf)
export const listEmailContacts = (q = '') => client.get<ApiEnvelope<{list: EmailContact[]}>>('/email/contacts', {params: {q}}).then(dataOf)
export const listRecentContacts = () => client.get<ApiEnvelope<{list: RecentContact[]}>>('/email/contacts/recent').then(dataOf)
export const saveEmailContact = (value: Partial<EmailContact>) => (value.id ? client.put<ApiEnvelope<EmailContact>>(`/email/contacts/${value.id}`, value) : client.post<ApiEnvelope<EmailContact>>('/email/contacts', value)).then(dataOf)
export const deleteEmailContact = (id: number) => client.delete(`/email/contacts/${id}`)
