import { useEffect, useState } from 'react'
import { Button, Card, Input, Modal, Select, Space, Tag, Typography, message } from 'antd'
import { Table } from '../../components/ResizableTable'
import { CheckOutlined, EyeOutlined, ReloadOutlined, UndoOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { useNavigate } from 'react-router-dom'
import { batchUpdateInquiryStatus, listInquiries, updateInquiryStatus, type Inquiry } from '../../api/inquiries'

const date = (value?: string) => value ? new Date(value).toLocaleString() : '—'
const inquiryTypeMeta: Record<string, { label: string; color: string }> = {
  wholesale: { label: '批发采购', color: 'blue' },
  cooperation: { label: '长期合作', color: 'purple' },
  other: { label: '其他', color: 'default' },
}
export default function InquiriesPage() {
  const navigate = useNavigate()
  const [rows, setRows] = useState<Inquiry[]>([]); const [selected, setSelected] = useState<number[]>([]); const [total, setTotal] = useState(0); const [page, setPage] = useState(1); const [size, setSize] = useState(20); const [q, setQ] = useState(''); const [status, setStatus] = useState<string>(); const [loading, setLoading] = useState(false); const [editing, setEditing] = useState<{ ids: number[]; status: Inquiry['status'] }>(); const [note, setNote] = useState('')
  async function load() { setLoading(true); try { const result = await listInquiries({ page, size, q, status }); setRows(result.list); setTotal(result.total); setSelected([]) } catch (e) { message.error((e as Error).message) } finally { setLoading(false) } }
  useEffect(() => { load() }, [page, size, q, status])
  function openStatus(ids: number[], next: Inquiry['status']) { setNote(''); setEditing({ ids, status: next }) }
  async function submitStatus() { if (!editing) return; try { if (editing.ids.length === 1) await updateInquiryStatus(editing.ids[0], editing.status, note); else await batchUpdateInquiryStatus(editing.ids, editing.status, note); setEditing(undefined); await load() } catch (e) { message.error((e as Error).message) } }
  const columns: ColumnsType<Inquiry> = [
    { title: 'ID', dataIndex: 'id', width: 72 },
    { title: '询盘时间', dataIndex: 'created_at', width: 175, render: date },
    { title: '联系人', dataIndex: 'name', width: 150, render: (v, r) => <div><Typography.Text strong>{v}</Typography.Text><br /><Typography.Text type="secondary">{r.locale.toUpperCase()}</Typography.Text></div> },
    { title: '询盘类型', dataIndex: 'inquiry_type', width: 120, render: (v) => { const meta = inquiryTypeMeta[v] || inquiryTypeMeta.other; return <Tag color={meta.color}>{meta.label}</Tag> } },
    { title: '联系方式', width: 230, render: (_, r) => <div><div>{r.email}</div><Typography.Text type="secondary">{r.phone || r.whatsapp || '—'}</Typography.Text></div> },
    { title: '来源 IP', dataIndex: 'source_ip', width: 150 },
    { title: '询盘内容', dataIndex: 'message', ellipsis: true, render: (v) => <Typography.Text ellipsis={{ tooltip: v }} style={{ maxWidth: 360, display: 'block' }}>{v}</Typography.Text> },
    { title: '状态', dataIndex: 'status', width: 100, render: (v) => <Tag color={v === 'processed' ? 'success' : 'processing'}>{v === 'processed' ? '已处理' : '待处理'}</Tag> },
    { title: '处理记录', width: 210, render: (_, r) => r.status === 'processed' ? <Typography.Text type="secondary">{r.operator || '—'} · {date(r.processed_at)}{r.note ? <><br />备注：{r.note}</> : null}</Typography.Text> : '—' },
    { title: '操作', fixed: 'right', width: 180, render: (_, r) => <Space size="small" wrap><Button size="small" icon={<EyeOutlined />} onClick={() => navigate(`/operations/inquiries/${r.id}`)}>详情</Button>{r.status === 'processed' ? <Button size="small" icon={<UndoOutlined />} onClick={() => openStatus([r.id], 'pending')}>设为待处理</Button> : <Button size="small" type="primary" icon={<CheckOutlined />} onClick={() => openStatus([r.id], 'processed')}>标记处理</Button>}</Space> },
  ]
  return <Space direction="vertical" size="middle" style={{ width: '100%' }}><div className="content-editor-header"><div><Typography.Title level={4} style={{ margin: 0 }}>询盘管理</Typography.Title><Typography.Text type="secondary">集中查看官网收到的 B2B 询盘，记录业务类型、跟进状态与内部备注。</Typography.Text></div><Button icon={<ReloadOutlined />} loading={loading} onClick={load}>刷新</Button></div><Card><Space wrap style={{ marginBottom: 16 }}><Input.Search allowClear placeholder="搜索联系人、邮箱或内容" style={{ width: 300 }} onSearch={(v) => { setPage(1); setQ(v.trim()) }} /><Select allowClear placeholder="处理状态" style={{ width: 140 }} value={status} onChange={(v) => { setPage(1); setStatus(v) }} options={[{ value: 'pending', label: '待处理' }, { value: 'processed', label: '已处理' }]} />{selected.length > 0 && <Space><Typography.Text>已选 {selected.length} 条</Typography.Text><Button type="primary" onClick={() => openStatus(selected, 'processed')}>批量标记处理</Button><Button onClick={() => openStatus(selected, 'pending')}>批量设为待处理</Button></Space>}</Space><Table rowKey="id" loading={loading} rowSelection={{ selectedRowKeys: selected, onChange: (keys) => setSelected(keys as number[]) }} columns={columns} dataSource={rows} scroll={{ x: 1370 }} pagination={{ current: page, pageSize: size, total, showSizeChanger: true, showTotal: (n) => `共 ${n} 条`, onChange: (p, s) => { setPage(p); setSize(s) } }} /></Card><Modal title={editing?.status === 'processed' ? '标记为已处理' : '重新设为待处理'} open={!!editing} okText="确认保存" cancelText="取消" onOk={submitStatus} onCancel={() => setEditing(undefined)}><Typography.Paragraph type="secondary">可填写本次操作的跟进备注，操作人和时间会自动记录。</Typography.Paragraph><Input.TextArea value={note} onChange={(e) => setNote(e.target.value)} maxLength={2000} showCount rows={5} placeholder="例如：已发送库存表，等待客户确认数量。" /></Modal></Space>
}
