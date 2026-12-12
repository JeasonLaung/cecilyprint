import { EditOutlined, PlusOutlined } from '@ant-design/icons'
import { Button, Card, Image, Input, Popconfirm, Select, Space, Tag, Typography, message } from 'antd'
import { Table } from '../../components/ResizableTable'
import type { ColumnsType } from 'antd/es/table'
import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { deleteContent, listContent, type ContentEntry, type ContentStatus, type ContentType } from '../../api/content'
import { getI18nSettings, type I18nLanguage } from '../../api/system'
import { publicFileURL } from '../../lib/fileUrl'

const fallbackLanguages: I18nLanguage[] = [
  { code: 'en', name: 'English', native_name: 'English', enabled: true, is_default: true, sort_order: 10 },
]

export default function ContentList({ type }: { type: ContentType }) {
  const nav = useNavigate()
  const [rows, setRows] = useState<ContentEntry[]>([])
  const [languages, setLanguages] = useState(fallbackLanguages)
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [size, setSize] = useState(20)
  const [locale, setLocale] = useState<string>()
  const [status, setStatus] = useState<ContentStatus>()
  const [q, setQ] = useState('')
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    getI18nSettings().then((settings) => setLanguages(settings.languages)).catch(() => undefined)
  }, [])

  useEffect(() => {
    let active = true
    listContent({ page, size, type, locale, status, q })
      .then((result) => {
        if (!active) return
        setRows(result.list)
        setTotal(result.total)
      })
      .catch((error) => message.error((error as Error).message))
      .finally(() => active && setLoading(false))
    return () => { active = false }
  }, [page, size, type, locale, status, q])

  async function remove(id: number) {
    try {
      await deleteContent(id)
      message.success('已删除')
      setRows((current) => current.filter((row) => row.id !== id))
      setTotal((current) => Math.max(0, current - 1))
    } catch (error) {
      message.error((error as Error).message)
    }
  }

  const basePath = `/content/${type}`
  const columns: ColumnsType<ContentEntry> = [
    { title: 'ID', dataIndex: 'id', width: 72 },
    { title: 'Logo', dataIndex: 'cover_image', width: 84, render: (value: string, row) => value ? <Image src={publicFileURL(value)} alt={row.title} width={52} height={42} style={{ objectFit: 'cover', borderRadius: 4 }} /> : '—' },
    { title: '标题', dataIndex: 'title', minWidth: 220, render: (value, row) => <Button type="link" style={{ padding: 0 }} onClick={() => nav(`${basePath}/${row.id}/edit`)}>{value}</Button> },
    { title: 'Slug', dataIndex: 'slug', minWidth: 180, render: (value) => <code>{value}</code> },
    {
      title: '语言', dataIndex: 'locale', width: 110,
      render: (value) => {
        const language = languages.find((item) => item.code === value)
        return <Tag color={language?.enabled === false ? 'default' : 'blue'}>{language?.native_name || value}</Tag>
      },
    },
    { title: '排序', dataIndex: 'sort_order', width: 70 },
    {
      title: '状态', dataIndex: 'status', width: 100,
      render: (value) => <Tag color={value === 'published' ? 'green' : value === 'draft' ? 'gold' : 'default'}>{value === 'published' ? '已发布' : value === 'draft' ? '草稿' : '已停用'}</Tag>,
    },
    { title: '发布时间', dataIndex: 'published_at', width: 180, render: (value) => value ? new Date(value).toLocaleString() : '-' },
    {
      title: '操作', fixed: 'right', width: 150,
      render: (_, row) => <Space>
        <Button size="small" icon={<EditOutlined />} onClick={() => nav(`${basePath}/${row.id}/edit`)}>编辑</Button>
        <Popconfirm title={`删除 ${row.title}？`} onConfirm={() => remove(row.id)}>
          <Button size="small" danger>删除</Button>
        </Popconfirm>
      </Space>,
    },
  ]

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    <div className="content-editor-header">
      <div>
        <Typography.Title level={4} style={{ margin: 0 }}>{type === 'blog' ? '博客管理' : type === 'page' ? '页面内容' : 'Knowledge 管理'}</Typography.Title>
        <Typography.Text type="secondary">管理多语言内容、发布状态和搜索展示信息。</Typography.Text>
      </div>
      <Button type="primary" icon={<PlusOutlined />} onClick={() => nav(`${basePath}/new`)}>新建内容</Button>
    </div>
    <Card>
      <Space wrap style={{ marginBottom: 16, width: '100%', justifyContent: 'space-between' }}>
        <Space wrap>
          <Input.Search allowClear placeholder="标题或 slug" onSearch={(value) => { setLoading(true); setPage(1); setQ(value) }} style={{ width: 220 }} />
          <Select allowClear placeholder="语言" options={languages.map((item) => ({ label: `${item.native_name} (${item.code})`, value: item.code }))} onChange={(value) => { setLoading(true); setPage(1); setLocale(value) }} style={{ width: 160 }} />
          <Select allowClear placeholder="状态" options={[
            { label: '草稿', value: 'draft' }, { label: '已发布', value: 'published' }, { label: '已停用', value: 'disabled' },
          ]} onChange={(value) => { setLoading(true); setPage(1); setStatus(value) }} style={{ width: 130 }} />
        </Space>
      </Space>
      <div className="responsive-table">
        <Table rowKey="id" loading={loading} columns={columns} dataSource={rows} scroll={{ x: 1140 }} pagination={{
          current: page, pageSize: size, total, showSizeChanger: true, showTotal: (count) => `共 ${count} 条`,
          onChange: (nextPage, nextSize) => { setLoading(true); setPage(nextPage); setSize(nextSize) },
        }} />
      </div>
    </Card>
  </Space>
}
