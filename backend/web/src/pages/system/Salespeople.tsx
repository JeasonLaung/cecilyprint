import { useEffect, useState } from 'react'
import {
  Avatar,
  Button,
  Card,
  Col,
  Form,
  Input,
  InputNumber,
  Modal,
  Popconfirm,
  Row,
  Select,
  Space,
  Switch,
  Tag,
  Typography,
  message,
} from 'antd'
import { Table } from '../../components/ResizableTable'
import { PlusOutlined, UserOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import FilePicker from '../../components/FilePicker'
import { publicFileURL } from '../../lib/fileUrl'
import LanguageFlag from '../../components/LanguageFlag'
import {
  createSalesperson,
  deleteSalesperson,
  listSalespeople,
  setDefaultSalesperson,
  updateSalesperson,
  type Salesperson,
} from '../../api/system'

type FormValues = Omit<Salesperson, 'id' | 'created_at' | 'updated_at'>

const languageOptions = [
  { value: 'en', country: '英国', language: '英语', label: '英国' },
  { value: 'de', country: '德国', language: '德语', label: '德国' },
  { value: 'fr', country: '法国', language: '法语', label: '法国' },
  { value: 'it', country: '意大利', language: '意大利语', label: '意大利' },
  { value: 'es', country: '西班牙', language: '西班牙语', label: '西班牙' },
  { value: 'nl', country: '荷兰', language: '荷兰语', label: '荷兰' },
  { value: 'pl', country: '波兰', language: '波兰语', label: '波兰' },
  { value: 'ro', country: '罗马尼亚', language: '罗马尼亚语', label: '罗马尼亚' },
  { value: 'ru', country: '俄罗斯', language: '俄语', label: '俄罗斯' },
  { value: 'uk', country: '乌克兰', language: '乌克兰语', label: '乌克兰' },
]

export default function SalespeoplePage() {
  const [rows, setRows] = useState<Salesperson[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [size, setSize] = useState(20)
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState<Salesperson | null>(null)
  const [filter, setFilter] = useState<{ q?: string; enabled?: boolean }>({})
  const [form] = Form.useForm<FormValues>()
  const avatar = Form.useWatch('avatar', form)

  async function load() {
    setLoading(true)
    try {
      const result = await listSalespeople({ page, size, ...filter })
      setRows(result.list)
      setTotal(result.total)
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [page, size, filter])

  function initializeForm(opened: boolean) {
    if (!opened) return
    form.resetFields()
    if (editing) form.setFieldsValue(editing)
    else form.setFieldsValue({ enabled: true, sort_order: 0, languages: [] })
  }

  function openCreate() {
    setEditing(null)
    setOpen(true)
  }

  function openEdit(row: Salesperson) {
    setEditing(row)
    setOpen(true)
  }

  async function submit() {
    const values = await form.validateFields()
    setSaving(true)
    try {
      if (editing) {
        await updateSalesperson(editing.id, values)
        message.success('销售人员已保存')
      } else {
        await createSalesperson(values)
        message.success('销售人员已创建')
      }
      setOpen(false)
      await load()
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setSaving(false)
    }
  }

  async function remove(row: Salesperson) {
    try {
      await deleteSalesperson(row.id)
      message.success('销售人员已删除')
      if (rows.length === 1 && page > 1) setPage(page - 1)
      else await load()
    } catch (error) {
      message.error((error as Error).message)
    }
  }

  async function toggleEnabled(row: Salesperson, enabled: boolean) {
    try {
      await updateSalesperson(row.id, { ...row, enabled })
      setRows((current) => current.map((item) => (item.id === row.id ? { ...item, enabled } : item)))
      message.success(enabled ? '已启用' : '已禁用')
    } catch (error) {
      message.error((error as Error).message)
    }
  }

  async function makeDefault(row: Salesperson) {
    try { await setDefaultSalesperson(row.id); await load(); message.success(`已将 ${row.name} 设为默认销售人员`) }
    catch (error) { message.error((error as Error).message) }
  }

  const columns: ColumnsType<Salesperson> = [
    { title: 'ID', dataIndex: 'id', width: 70 },
    {
      title: '销售人员',
      dataIndex: 'name',
      width: 190,
      render: (name: string, row) => (
        <Space>
          <Avatar src={publicFileURL(row.avatar) || undefined} icon={<UserOutlined />} />
          <div>
            <div>{name} {row.is_default && <Tag color="blue">默认</Tag>}</div>
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              {row.position || '未设置职位'}
            </Typography.Text>
          </div>
        </Space>
      ),
    },
    { title: '手机', dataIndex: 'phone', width: 150, render: (value) => value || '-' },
    { title: 'WhatsApp', dataIndex: 'whatsapp', width: 160, render: (value) => value || '-' },
    { title: 'Email', dataIndex: 'email', width: 220, render: (value) => value || '-' },
    {
      title: '语言',
      dataIndex: 'languages',
      width: 180,
      render: (values?: string[] | null) => values?.length
        ? values.map((value) => {
            const language = languageOptions.find((item) => item.value === value)
            return <span key={value} title={language?.language} style={{ display: 'inline-block', marginRight: 6 }}><LanguageFlag code={value} /></span>
          })
        : '-',
    },
    { title: '排序', dataIndex: 'sort_order', width: 80 },
    {
      title: '状态',
      dataIndex: 'enabled',
      width: 120,
      render: (enabled: boolean, row) => (
        <Space>
          <Switch size="small" checked={enabled} onChange={(checked) => toggleEnabled(row, checked)} />
          <Tag color={enabled ? 'green' : 'default'}>{enabled ? '启用' : '禁用'}</Tag>
        </Space>
      ),
    },
    {
      title: '操作',
      fixed: 'right',
      width: 260,
      render: (_, row) => (
        <Space>
          <Button size="small" onClick={() => makeDefault(row)} disabled={!row.enabled || row.is_default}>设为默认</Button>
          <Button size="small" onClick={() => openEdit(row)}>编辑</Button>
          <Popconfirm
            title={`删除销售人员“${row.name}”？`}
            description="删除后不可恢复。"
            okText="删除"
            cancelText="取消"
            onConfirm={() => remove(row)}
          >
            <Button size="small" danger>删除</Button>
          </Popconfirm>
        </Space>
      ),
    },
  ]

  return (
    <Space direction="vertical" size="middle" style={{ width: '100%' }}>
      <Typography.Title level={4} style={{ margin: 0 }}>销售人员管理</Typography.Title>
      <Card>
        <Space style={{ marginBottom: 16, width: '100%', justifyContent: 'space-between' }} wrap>
          <Space wrap>
            <Input.Search
              placeholder="搜索姓名 / 联系方式 / 职位"
              allowClear
              style={{ width: 280 }}
              onSearch={(q) => {
                setPage(1)
                setFilter((current) => ({ ...current, q }))
              }}
            />
            <Select
              placeholder="启用状态"
              allowClear
              style={{ width: 130 }}
              options={[
                { label: '启用', value: true },
                { label: '禁用', value: false },
              ]}
              onChange={(enabled) => {
                setPage(1)
                setFilter((current) => ({ ...current, enabled }))
              }}
            />
          </Space>
          <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>新增销售人员</Button>
        </Space>
        <Table
          rowKey="id"
          loading={loading}
          columns={columns}
          dataSource={rows}
          scroll={{ x: 1420 }}
          pagination={{
            current: page,
            pageSize: size,
            total,
            showSizeChanger: true,
            showTotal: (count) => `共 ${count} 人`,
            onChange: (nextPage, nextSize) => {
              setPage(nextSize !== size ? 1 : nextPage)
              setSize(nextSize)
            },
          }}
        />
      </Card>

      <Modal
        title={editing ? '编辑销售人员' : '新增销售人员'}
        open={open}
        confirmLoading={saving}
        okText="保存"
        cancelText="取消"
        width={720}
        onOk={submit}
        onCancel={() => setOpen(false)}
        afterOpenChange={initializeForm}
        destroyOnHidden
      >
        <Form form={form} layout="vertical" preserve={false}>
          <Row gutter={16}>
            <Col span={12}>
              <Form.Item name="name" label="姓名" rules={[{ required: true, whitespace: true, message: '请输入姓名' }, { max: 100 }]}>
                <Input placeholder="例如：Alice Chen" />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="position" label="职位" rules={[{ max: 100 }]}>
                <Input placeholder="例如：Sales Manager" />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="phone" label="手机" rules={[{ max: 50 }]}>
                <Input placeholder="例如：+86 138 0000 0000" />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="whatsapp" label="WhatsApp" rules={[{ max: 50 }]}>
                <Input placeholder="包含国家区号，例如：+49 151 ..." />
              </Form.Item>
            </Col>
            <Col span={16}>
              <Form.Item name="email" label="Email" rules={[{ type: 'email', message: '请输入有效的 Email' }, { max: 160 }]}>
                <Input placeholder="sales@example.com" />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="sort_order" label="排序" tooltip="数字越小越靠前">
                <InputNumber precision={0} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={24}>
              <Form.Item name="address" label="地址" rules={[{ max: 500 }]}>
                <Input.TextArea rows={2} showCount maxLength={500} />
              </Form.Item>
            </Col>
            <Col span={24}>
              <Form.Item name="languages" label="语言" tooltip="选择该销售人员可使用的语言">
                <Select
                  mode="multiple"
                  allowClear
                  placeholder="请选择语言"
                  options={languageOptions}
                  optionFilterProp="label"
                  optionRender={(option) => {
                    const language = languageOptions.find((item) => item.value === option.value)
                    return <Space size={8}><LanguageFlag code={String(option.value)} /><span>{language?.country}</span></Space>
                  }}
                />
              </Form.Item>
            </Col>
            <Col span={24}>
              <Form.Item label="头像">
                <Space align="start" style={{ width: '100%' }}>
                  <Avatar size={64} src={publicFileURL(avatar) || undefined} icon={<UserOutlined />} />
                  <Form.Item name="avatar" noStyle>
                    <FilePicker accept="image/*" maxSize={5} />
                  </Form.Item>
                </Space>
              </Form.Item>
            </Col>
            <Col span={24}>
              <Form.Item name="remark" label="备注" rules={[{ max: 500 }]}>
                <Input.TextArea rows={3} showCount maxLength={500} />
              </Form.Item>
            </Col>
            <Col span={24}>
              <Form.Item name="enabled" label="启用" valuePropName="checked">
                <Switch checkedChildren="启用" unCheckedChildren="禁用" />
              </Form.Item>
            </Col>
          </Row>
        </Form>
      </Modal>
    </Space>
  )
}
