import client, { type ApiEnvelope, type PageResult } from './client'

export type CampaignStatus = 'draft' | 'sending' | 'completed' | 'partial' | 'failed'

export interface MarketingTemplate {
  id: number
  name: string
  subject: string
  body: string
  created_at: string
  updated_at: string
}

export interface MarketingCampaign {
  id: number
  name: string
  template_id?: number | null
  subject: string
  body: string
  status: CampaignStatus
  recipient_count: number
  success_count: number
  failure_count: number
  error_message?: string
  started_at?: string
  finished_at?: string
  created_at: string
  updated_at: string
}

export interface EmailDraft {
  id: number
  recipients: string[]
  cc: string[]
  bcc: string[]
  from_mailbox_id?: number
  send_separately: boolean
  from_email?: string
  from_name?: string
  subject: string
  body: string
  attachments: string[]
  status: CampaignStatus
  delivery_status?: 'sending' | 'sent' | 'failed' | 'partial' | 'unknown'
  sent_at?: string
  recipient_count: number
  success_count: number
  failure_count: number
  error_message?: string
  started_at?: string
  finished_at?: string
  created_at: string
  updated_at: string
}

export interface MarketingDelivery {
  id: number
  type: 'marketing' | 'inventory_prices' | 'email_draft' | 'template_test'
  source_id: number
  subscriber_id: number
  email: string
  status: 'sending' | 'sent' | 'failed'
  error_message?: string
  sent_at?: string
	first_opened_at?: string
	last_opened_at?: string
	open_count: number
	first_clicked_at?: string
	last_clicked_at?: string
	click_count: number
}

export interface MarketingSendLog extends MarketingDelivery {
  source_name: string
  subject: string
}

export interface MarketingOpenEvent {
  id: number
  opened_at: string
  client_ip: string
  user_agent: string
  source_continent: string
  source_country: string
  source_city: string
}

export interface MarketingClickEvent extends MarketingOpenEvent {
  clicked_at: string
  url: string
}

export interface MarketingStats {
  days: number
  summary: {
    sent: number
    opened: number
    clicked: number
    open_rate: number
    click_rate: number
    total_opens: number
    total_clicks: number
  }
  trend: Array<{ date: string; sent: number; opened: number; clicked: number }>
}

type MarketingContentInput = { name: string; subject: string; body: string }
export type CampaignInput = MarketingContentInput & { template_id?: number | null }
export type EmailDraftInput = Pick<EmailDraft, 'recipients' | 'cc' | 'bcc' | 'from_mailbox_id' | 'send_separately' | 'subject' | 'body' | 'attachments'>

function dataOf<T>(response: { data: ApiEnvelope<T> }): T {
  if (response.data.code !== 0 || response.data.data === undefined) throw new Error(response.data.message)
  return response.data.data
}

export const listMarketingTemplates = (params: { page?: number; size?: number; q?: string } = {}) =>
  client.get<ApiEnvelope<PageResult<MarketingTemplate>>>('/operations/marketing/templates', { params }).then(dataOf)

export const createMarketingTemplate = (body: MarketingContentInput) =>
  client.post<ApiEnvelope<MarketingTemplate>>('/operations/marketing/templates', body).then(dataOf)

export const updateMarketingTemplate = (id: number, body: MarketingContentInput) =>
  client.put<ApiEnvelope<MarketingTemplate>>(`/operations/marketing/templates/${id}`, body).then(dataOf)

export const deleteMarketingTemplate = (id: number) =>
  client.delete<ApiEnvelope<{ deleted: boolean }>>(`/operations/marketing/templates/${id}`).then(dataOf)

export const getMarketingTemplate = (id: number) =>
  client.get<ApiEnvelope<MarketingTemplate>>(`/operations/marketing/templates/${id}`).then(dataOf)

export const sendMarketingTemplateTest = (id: number, email: string) =>
  client.post<ApiEnvelope<MarketingDelivery>>(`/operations/marketing/templates/${id}/test-send`, { email }).then(dataOf)

export const listMarketingCampaigns = (params: { page?: number; size?: number; q?: string; status?: CampaignStatus } = {}) =>
  client.get<ApiEnvelope<PageResult<MarketingCampaign>>>('/operations/marketing/campaigns', { params }).then(dataOf)

export const getMarketingCampaign = (id: number) =>
  client.get<ApiEnvelope<MarketingCampaign>>(`/operations/marketing/campaigns/${id}`).then(dataOf)

export const createMarketingCampaign = (body: CampaignInput) =>
  client.post<ApiEnvelope<MarketingCampaign>>('/operations/marketing/campaigns', body).then(dataOf)

export const updateMarketingCampaign = (id: number, body: CampaignInput) =>
  client.put<ApiEnvelope<MarketingCampaign>>(`/operations/marketing/campaigns/${id}`, body).then(dataOf)

export const deleteMarketingCampaign = (id: number) =>
  client.delete<ApiEnvelope<{ deleted: boolean }>>(`/operations/marketing/campaigns/${id}`).then(dataOf)

export const sendMarketingCampaign = (id: number) =>
  client.post<ApiEnvelope<MarketingCampaign>>(`/operations/marketing/campaigns/${id}/send`).then(dataOf)

export const listMarketingDeliveries = (id: number, params: { page?: number; size?: number; status?: string } = {}) =>
  client.get<ApiEnvelope<PageResult<MarketingDelivery>>>(`/operations/marketing/campaigns/${id}/deliveries`, { params }).then(dataOf)

export const listEmailDrafts = (params: { page?: number; size?: number; q?: string; status?: CampaignStatus } = {}) =>
  client.get<ApiEnvelope<PageResult<EmailDraft>>>('/operations/marketing/drafts', { params }).then(dataOf)

export const listSentEmails = (params: { page?: number; size?: number; q?: string } = {}) =>
  client.get<ApiEnvelope<PageResult<EmailDraft>>>('/operations/marketing/sent', { params }).then(dataOf)

export const getEmailDraft = (id: number) =>
  client.get<ApiEnvelope<EmailDraft>>(`/operations/marketing/drafts/${id}`).then(dataOf)

const silentSuccess = { headers: { 'X-Admin-Silent-Success': 'true' } }

export const createEmailDraft = (body: EmailDraftInput, silent = false) =>
  client.post<ApiEnvelope<EmailDraft>>('/operations/marketing/drafts', body, silent ? silentSuccess : undefined).then(dataOf)

export const updateEmailDraft = (id: number, body: EmailDraftInput, silent = false) =>
  client.put<ApiEnvelope<EmailDraft>>(`/operations/marketing/drafts/${id}`, body, silent ? silentSuccess : undefined).then(dataOf)

export const deleteEmailDraft = (id: number) =>
  client.delete<ApiEnvelope<{ deleted: boolean }>>(`/operations/marketing/drafts/${id}`).then(dataOf)

export const batchDeleteEmailDrafts = (ids: number[]) =>
  client.post<ApiEnvelope<{ deleted: number }>>('/operations/marketing/drafts/batch-delete', { ids }).then(dataOf)

export const sendEmailDraft = (id: number) =>
  client.post<ApiEnvelope<EmailDraft>>(`/operations/marketing/drafts/${id}/send`).then(dataOf)

export const listEmailDraftDeliveries = (id: number, params: { page?: number; size?: number; status?: string } = {}) =>
  client.get<ApiEnvelope<PageResult<MarketingDelivery>>>(`/operations/marketing/drafts/${id}/deliveries`, { params }).then(dataOf)

export const listMarketingSendLogs = (params: { page?: number; size?: number; q?: string; status?: string; engagement?: string; type?: string } = {}) =>
  client.get<ApiEnvelope<PageResult<MarketingSendLog>>>('/operations/marketing/send-logs', { params }).then(dataOf)

export const listMarketingOpenEvents = (id: number, params: { page?: number; size?: number } = {}) =>
  client.get<ApiEnvelope<PageResult<MarketingOpenEvent>>>(`/operations/marketing/send-logs/${id}/open-events`, { params }).then(dataOf)

export const listMarketingClickEvents = (id: number, params: { page?: number; size?: number } = {}) =>
  client.get<ApiEnvelope<PageResult<MarketingClickEvent>>>(`/operations/marketing/send-logs/${id}/click-events`, { params }).then(dataOf)

export const getMarketingStats = (days: 7 | 30 | 90 = 30, type?: string) =>
  client.get<ApiEnvelope<MarketingStats>>('/operations/marketing/stats', { params: { days, type } }).then(dataOf)
