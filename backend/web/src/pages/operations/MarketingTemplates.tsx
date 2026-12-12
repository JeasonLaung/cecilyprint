import { CopyOutlined, DeleteOutlined, EditOutlined, PlusOutlined } from '@ant-design/icons'
import { Button, Card, Input, Popconfirm, Space, Typography, message } from 'antd'
import { Table } from '../../components/ResizableTable'
import type { ColumnsType } from 'antd/es/table'
import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { deleteMarketingTemplate, listMarketingTemplates, type MarketingTemplate } from '../../api/marketing'

export default function MarketingTemplatesPage() {
  const navigate = useNavigate()
  const [rows, setRows] = useState<MarketingTemplate[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [size, setSize] = useState(20)
  const [q, setQ] = useState('')
  const [loading, setLoading] = useState(true)

  async function load() {
    setLoading(true)
    try {
      const result = await listMarketingTemplates({ page, size, q })
      setRows(result.list)
      setTotal(result.total)
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => { void load() }, [page, size, q])

  async function remove(row: MarketingTemplate) {
    try {
      await deleteMarketingTemplate(row.id)
      message.success('模板已删除，已创建活动中的内容不会受影响')
      await load()
    } catch (error) {
      message.error((error as Error).message)
    }
  }

  const columns: ColumnsType<MarketingTemplate> = [
    { title: 'ID', dataIndex: 'id', width: 70 },
    { title: '模板名称', dataIndex: 'name', minWidth: 200 },
    { title: '邮件主题', dataIndex: 'subject', minWidth: 300 },
    { title: '更新时间', dataIndex: 'updated_at', width: 180, render: (value) => new Date(value).toLocaleString() },
    {
      title: '操作', fixed: 'right', width: 260,
      render: (_, row) => <Space>
        <Button size="small" icon={<EditOutlined />} onClick={() => navigate(`/email/templates/${row.id}/edit`)}>编辑</Button>
        <Button size="small" icon={<CopyOutlined />} onClick={() => navigate(`/email/templates/new?copy=${row.id}`)}>复制</Button>
        <Popconfirm title={`删除模板“${row.name}”？`} description="不会影响已经复用该模板的活动。" onConfirm={() => remove(row)}>
          <Button size="small" danger icon={<DeleteOutlined />}>删除</Button>
        </Popconfirm>
      </Space>,
    },
  ]

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    <div className="content-editor-header">
      <div>
        <Typography.Title level={4} style={{ margin: 0 }}>模板管理</Typography.Title>
        <Typography.Text type="secondary">维护可复用并可追踪打开与点击的邮件内容。</Typography.Text>
      </div>
      <Button type="primary" icon={<PlusOutlined />} onClick={() => navigate('/email/templates/new')}>新建模板</Button>
    </div>
    <Card>
      <Input.Search allowClear placeholder="搜索模板名称或主题" onSearch={(value) => { setPage(1); setQ(value.trim()) }} style={{ width: 280, marginBottom: 16 }} />
      <Table rowKey="id" loading={loading} columns={columns} dataSource={rows} scroll={{ x: 1000 }} pagination={{
        current: page, pageSize: size, total, showSizeChanger: true, showTotal: (count) => `共 ${count} 个模板`,
        onChange: (nextPage, nextSize) => { setPage(nextPage); setSize(nextSize) },
      }} />
    </Card>
  </Space>
}
