import client, { type ApiEnvelope, type PageResult } from './client'

export interface Inquiry { attachments?: {id:number;name:string;url:string}[]; id: number; created_at: string; name: string; email: string; phone: string; whatsapp: string; message: string; locale: string; inquiry_type: 'wholesale' | 'cooperation' | 'other'; source_ip: string; source_continent: string; source_country: string; source_region: string; source_location: string; status: 'pending' | 'processed'; note?: string; processed_at?: string; processed_by?: number; operator?: string }
export interface InquiryQuery { page?: number; size?: number; q?: string; status?: string }
export const listInquiries = async (params: InquiryQuery = {}) => (await client.get<ApiEnvelope<PageResult<Inquiry>>>('/operations/inquiries', { params })).data.data!
export const getInquiry = async (id: number) => (await client.get<ApiEnvelope<Inquiry>>(`/operations/inquiries/${id}`)).data.data!
export const updateInquiryStatus = async (id: number, status: Inquiry['status'], note: string) => (await client.patch<ApiEnvelope>(`/operations/inquiries/${id}/status`, { status, note })).data
export const batchUpdateInquiryStatus = async (ids: number[], status: Inquiry['status'], note: string) => (await client.patch<ApiEnvelope>('/operations/inquiries/batch/status', { ids, status, note })).data
