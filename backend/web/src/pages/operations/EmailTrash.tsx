import { DeleteOutlined, ReloadOutlined, UndoOutlined } from '@ant-design/icons'
import { Button, Card, Popconfirm, Space, Table, Typography, message } from 'antd'
import { useEffect, useState } from 'react'
import { destroyEmailTrash, listEmailTrash, restoreEmailTrash, type EmailTrashItem } from '../../api/emailTrash'
import { emailListTime } from './emailListUtils'

function folderName(value: string) { return value === 'draft' ? '草稿箱' : value === 'inbox' ? '收件箱' : '发件箱' }

export default function EmailTrashPage() {
  const [rows, setRows] = useState<EmailTrashItem[]>([]); const [total, setTotal] = useState(0); const [loading, setLoading] = useState(true)
  async function load() { setLoading(true); try { const result = await listEmailTrash({ size: 200 }); setRows(result.list); setTotal(result.total) } catch (error) { message.error((error as Error).message) } finally { setLoading(false) } }
  useEffect(() => { void load() }, [])
  async function restore(row: EmailTrashItem) { try { await restoreEmailTrash(row.id); await load() } catch (error) { message.error((error as Error).message) } }
  async function destroy(row: EmailTrashItem) { try { await destroyEmailTrash(row.id); await load() } catch (error) { message.error((error as Error).message) } }
  return <Space direction="vertical" size="middle" style={{ width: '100%' }}><div className="content-editor-header"><div><Typography.Title level={4} style={{ margin: 0 }}>垃圾箱</Typography.Title><Typography.Text type="secondary">已删除邮件会暂存于此；再次删除将永久移除。</Typography.Text></div><Button icon={<ReloadOutlined />} loading={loading} onClick={load}>刷新</Button></div><Card className="email-list-card"><div className="email-list-toolbar"><Typography.Text type="secondary">共 {total} 封</Typography.Text></div><Table className="email-list-table" rowKey="id" loading={loading} showHeader={false} size="small" dataSource={rows} columns={[{ key: 'folder', width: 86, render: (_, row) => <Typography.Text type="secondary">{folderName(row.previous_folder)}</Typography.Text> }, { key: 'sender', width: 220, render: (_, row) => <Typography.Text className="email-list-sender">{row.direction === 'inbound' ? row.from_email : row.recipients.filter((item) => item.kind === 'to').map((item) => item.email).join(', ')}</Typography.Text> }, { key: 'content', render: (_, row) => <Typography.Text className="email-list-subject">{row.subject || '无主题'}</Typography.Text> }, { key: 'time', width: 132, align: 'right', render: (_, row) => <Typography.Text type="secondary" className="email-list-time">{emailListTime(row.updated_at)}</Typography.Text> }, { key: 'actions', width: 140, align: 'right', render: (_, row) => <Space size={0}><Button type="text" size="small" icon={<UndoOutlined />} onClick={() => void restore(row)}>恢复</Button><Popconfirm title="再次删除后将永久移除，确认吗？" onConfirm={() => void destroy(row)}><Button type="text" size="small" danger icon={<DeleteOutlined />}>删除</Button></Popconfirm></Space> }]} scroll={{ x: 660 }} /></Card></Space>
}
