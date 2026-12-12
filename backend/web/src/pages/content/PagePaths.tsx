import { useEffect, useMemo, useState } from 'react'
import { Button, Card, Form, Input, Modal, Select, Space, Tag, Typography, message } from 'antd'
import { Table } from '../../components/ResizableTable'
import { Link } from 'react-router-dom'
import { listPagePaths, savePagePath, type PageKind, type PagePathItem } from '../../api/pagePaths'

const kindLabels: Record<PageKind, string> = {
  product: '商品详情', category: '商品类目', blog: '博客详情', knowledge: 'Knowledge 详情',
}
const editorPath = (item: PagePathItem) => item.kind === 'product' ? `/product/products/${item.entity_id}` : item.kind === 'category' ? '/product/categories' : `/content/${item.kind}/${item.entity_id}/edit`

export default function PagePaths() {
  const [items, setItems] = useState<PagePathItem[]>([])
  const [loading, setLoading] = useState(false)
  const [kind, setKind] = useState<PageKind | 'all'>('all')
  const [locale, setLocale] = useState<'en' | 'es' | 'all'>('all')
  const [query, setQuery] = useState('')
  const [editing, setEditing] = useState<PagePathItem | null>(null)
  const [saving, setSaving] = useState(false)
  const [form] = Form.useForm<{ path: string }>()

  async function load() {
    setLoading(true)
    try { setItems(await listPagePaths()) }
    catch (error) { message.error((error as Error).message) }
    finally { setLoading(false) }
  }
  useEffect(() => { void load() }, [])

  const rows = useMemo(() => items.filter(item =>
    (kind === 'all' || item.kind === kind) &&
    (locale === 'all' || item.locale === locale) &&
    (!query.trim() || `${item.title} ${item.default_path} ${item.path}`.toLowerCase().includes(query.trim().toLowerCase()))
  ), [items, kind, locale, query])

  function open(item: PagePathItem) {
    setEditing(item)
    form.setFieldsValue({ path: item.path || item.default_path })
  }

  async function save() {
    if (!editing) return
    const values = await form.validateFields()
    setSaving(true)
    try {
      await savePagePath({ kind: editing.kind, entity_id: editing.entity_id, locale: editing.locale, path: values.path.trim() === editing.default_path ? '' : values.path.trim() })
      setEditing(null)
      await load()
      message.success('路径已保存；重新构建前端后生效')
    } catch (error) { message.error((error as Error).message) }
    finally { setSaving(false) }
  }

  return <Card title="专页路径管理">
    <Typography.Paragraph type="secondary">为商品、类目、博客和 Knowledge 详情页设置发布路径。例如将英文博客 /en/blog/abcd/ 改为 /abcd/，西班牙文页面使用 /es/abcd/。sitemap-index.xml 地址不变。保存后需重新构建前端。</Typography.Paragraph>
    <Space wrap style={{ marginBottom: 16 }}>
      <Select value={kind} onChange={setKind} style={{ width: 165 }} options={[{ value: 'all', label: '全部页面' }, ...Object.entries(kindLabels).map(([value, label]) => ({ value, label }))]} />
      <Select value={locale} onChange={setLocale} style={{ width: 115 }} options={[{ value: 'all', label: '全部语言' }, { value: 'en', label: 'EN' }, { value: 'es', label: 'ES' }]} />
      <Input.Search allowClear placeholder="搜索标题或路径" value={query} onChange={event => setQuery(event.target.value)} style={{ width: 260 }} />
    </Space>
    <Table rowKey={item => `${item.kind}:${item.entity_id}:${item.locale}`} dataSource={rows} loading={loading} scroll={{ x: 1100 }} pagination={{ pageSize: 20 }} columns={[
      { title: '类型', dataIndex: 'kind', width: 135, render: (value: PageKind) => kindLabels[value] },
      { title: '语言', dataIndex: 'locale', width: 75, render: (value: string) => value.toUpperCase() },
      { title: '页面', dataIndex: 'title', width: 210 },
      { title: '状态', dataIndex: 'status', width: 90, render: (value: string) => <Tag>{value}</Tag> },
      { title: '默认路径', dataIndex: 'default_path', width: 230, render: (value: string) => <Typography.Text code>{value}</Typography.Text> },
      { title: '发布路径', width: 230, render: (_: unknown, item: PagePathItem) => <Typography.Text code>{item.path || item.default_path}</Typography.Text> },
      { title: '操作', width: 190, fixed: 'right', render: (_: unknown, item: PagePathItem) => <Space><Button size="small" onClick={() => open(item)}>设置路径</Button><Link to={editorPath(item)}>编辑内容</Link></Space> },
    ]} />
    <Modal title={editing ? `设置路径 · ${editing.title}` : '设置路径'} open={!!editing} onCancel={() => setEditing(null)} onOk={save} okButtonProps={{ loading: saving }} destroyOnHidden>
      {editing && <Form form={form} layout="vertical">
        <Typography.Paragraph type="secondary">默认路径：{editing.default_path}</Typography.Paragraph>
        <Form.Item name="path" label="发布路径" rules={[{ required: true, message: '请输入路径' }, { pattern: editing.locale === 'en' ? /^\/(?!es\/)[a-z0-9]+(?:-[a-z0-9]+)*(?:\/[a-z0-9]+(?:-[a-z0-9]+)*)*\/?$/ : /^\/es\/[a-z0-9]+(?:-[a-z0-9]+)*(?:\/[a-z0-9]+(?:-[a-z0-9]+)*)*\/?$/, message: editing.locale === 'en' ? '使用 /abcd/ 或 /en/abcd/ 格式' : '使用 /es/abcd/ 格式' }]}>
          <Input placeholder={editing.locale === 'en' ? '/abcd/' : '/es/abcd/'} />
        </Form.Item>
        <Typography.Text type="secondary">输入默认路径可恢复原地址。保留栏目名和路径冲突会由服务端检查。</Typography.Text>
      </Form>}
    </Modal>
  </Card>
}
