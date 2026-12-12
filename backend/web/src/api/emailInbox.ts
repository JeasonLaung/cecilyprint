import client, { type ApiEnvelope, type PageResult } from './client'

export interface EmailInboxMessage {
  id: number
  from_email: string
  from_name: string
  to_email: string
  subject: string
  text_body: string
  html_body: string
  received_at: string
  read_at?: string
  attachments?: EmailInboxAttachment[]
}

export interface EmailInboxAttachment {
  index: number
  name: string
  size: number
}

function dataOf<T>(response: { data: ApiEnvelope<T> }): T {
  if (response.data.code !== 0 || response.data.data === undefined) throw new Error(response.data.message)
  return response.data.data
}

export const listEmailInboxMessages = (params: { page?: number; size?: number; q?: string; unread?: boolean } = {}) =>
  client.get<ApiEnvelope<PageResult<EmailInboxMessage>>>('/email/inbox', { params }).then(dataOf)

export const getEmailInboxMessage = (id: number) =>
  client.get<ApiEnvelope<EmailInboxMessage>>(`/email/inbox/${id}`).then(dataOf)

export async function downloadEmailInboxAttachment(messageId: number, attachment: EmailInboxAttachment) {
  const response = await client.get<Blob>(`/email/inbox/${messageId}/attachments/${attachment.index}`, { responseType: 'blob' })
  const url = URL.createObjectURL(response.data)
  const link = document.createElement('a')
  link.href = url
  link.download = attachment.name
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

export const deleteEmailInboxMessage = (id: number) => client.delete(`/email/inbox/${id}`)
export const batchDeleteEmailInboxMessages = (ids: number[]) => client.post('/email/inbox/batch-delete', { ids })
