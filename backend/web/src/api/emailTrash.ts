import client, { type ApiEnvelope, type PageResult } from './client'

export type EmailTrashItem = { id: number; folder: string; previous_folder: string; direction: string; from_email: string; subject: string; updated_at: string; recipients: Array<{ email: string; kind: string }> }
function dataOf<T>(response: { data: ApiEnvelope<T> }): T { if (response.data.code !== 0 || response.data.data === undefined) throw new Error(response.data.message); return response.data.data }
export const listEmailTrash = (params: { page?: number; size?: number } = {}) => client.get<ApiEnvelope<PageResult<EmailTrashItem>>>('/email/trash', { params }).then(dataOf)
export const restoreEmailTrash = (id: number) => client.post(`/email/trash/${id}/restore`)
export const destroyEmailTrash = (id: number) => client.delete(`/email/trash/${id}`)
