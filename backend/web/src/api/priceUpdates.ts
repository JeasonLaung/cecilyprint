import client, { type ApiEnvelope, type PageResult } from './client'
import type { MarketingCampaign } from './marketing'

export interface PriceSubscriber {
  id: number
  email: string
  acquisition_type: 'self_subscribed' | 'imported'
  locale: string
  status: string
  inventory_updates: boolean
  daily_price_updates: boolean
  marketing_emails: boolean
  confirmed_at?: string
  unsubscribed_at?: string
	  unsubscribed_by_user: boolean
  disabled_at?: string
  disabled_reason?: string
  last_sent_at?: string
  consecutive_failures: number
  source_ip: string
  source_continent: string
  source_country: string
  source_city: string
  created_at: string
}
export interface PriceEmailTemplates {
  from_name: string
  confirmation_subject: string
  confirmation_body: string
  digest_subject: string
  digest_body: string
}
export interface InventoryPriceBroadcastPreview { template_id: number; subject: string; body: string; recipient_count: number }
export interface InventoryPriceBroadcastInput { template_id: number; inventory_prices: string; confirmed?: boolean }

export async function listPriceSubscribers(params: { page?: number; size?: number; status?: string; acquisition_type?: string; q?: string } = {}) {
  const { data } = await client.get<ApiEnvelope<PageResult<PriceSubscriber>>>('/operations/price-updates/subscribers', { params })
  if (data.code !== 0) throw new Error(data.message)
  return data.data!
}
export async function disablePriceSubscriber(id: number) {
  const { data } = await client.put<ApiEnvelope>(`/operations/price-updates/subscribers/${id}/disable`)
  if (data.code !== 0) throw new Error(data.message)
}

export type PriceSubscriberUpdate = Pick<PriceSubscriber, 'status' | 'inventory_updates' | 'daily_price_updates' | 'marketing_emails' | 'unsubscribed_by_user'>
export async function updatePriceSubscriber(id: number, input: PriceSubscriberUpdate) {
  const { data } = await client.put<ApiEnvelope<PriceSubscriber>>(`/operations/price-updates/subscribers/${id}`, input)
  if (data.code !== 0) throw new Error(data.message)
  return data.data!
}

export async function resendPriceSubscriberConfirmation(id: number) {
  const { data } = await client.post<ApiEnvelope>(`/operations/price-updates/subscribers/${id}/resend-confirmation`)
  if (data.code !== 0) throw new Error(data.message)
}

export async function getPriceEmailTemplates() {
  const { data } = await client.get<ApiEnvelope<PriceEmailTemplates>>('/operations/price-updates/email-templates')
  if (data.code !== 0) throw new Error(data.message)
  return data.data!
}

export async function updatePriceEmailTemplates(templates: PriceEmailTemplates) {
  const { data } = await client.put<ApiEnvelope<PriceEmailTemplates>>('/operations/price-updates/email-templates', templates)
  if (data.code !== 0) throw new Error(data.message)
  return data.data!
}
export async function previewInventoryPriceBroadcast(input: InventoryPriceBroadcastInput) {
  const { data } = await client.post<ApiEnvelope<InventoryPriceBroadcastPreview>>('/operations/inventory-price-broadcast/preview', input)
  if (data.code !== 0) throw new Error(data.message)
  return data.data!
}

export async function broadcastInventoryPrices(input: InventoryPriceBroadcastInput) {
  const { data } = await client.post<ApiEnvelope<MarketingCampaign>>('/operations/inventory-price-broadcast', input)
  if (data.code !== 0) throw new Error(data.message)
  return data.data!
}

export async function listInventoryPriceBroadcasts(params: { page?: number; size?: number } = {}) {
  const { data } = await client.get<ApiEnvelope<PageResult<MarketingCampaign>>>('/operations/inventory-price-broadcast/broadcasts', { params })
  if (data.code !== 0) throw new Error(data.message)
  return data.data!
}
