import { DeleteOutlined, GlobalOutlined, PlusOutlined, SaveOutlined } from '@ant-design/icons'
import {
  Alert, Button, Card, Form, Input, InputNumber, Modal, Popconfirm, Space,
  Switch, Tag, Typography, message,
} from 'antd'
import { Table } from '../../components/ResizableTable'
import { useEffect, useState } from 'react'
import {
  getI18nSettings, updateI18nSettings, type I18nLanguage,
} from '../../api/system'

const emptyLanguage: I18nLanguage = {
  code: '', name: '', native_name: '', enabled: true, is_default: false, sort_order: 10,
}

export default function InternationalizationPage() {
  const [languages, setLanguages] = useState<I18nLanguage[]>([])
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm<I18nLanguage>()

  useEffect(() => {
    getI18nSettings()
      .then((settings) => setLanguages(settings.languages))
      .catch((error) => message.error((error as Error).message))
      .finally(() => setLoading(false))
  }, [])

  function initializeForm(opened: boolean) {
    if (!opened) return
    form.resetFields()
    form.setFieldsValue({ ...emptyLanguage, sort_order: (languages.length + 1) * 10 })
  }

  function addLanguage() {
    setOpen(true)
  }

  async function confirmAdd() {
    const language = await form.validateFields()
    if (languages.some((item) => item.code === language.code)) {
      message.error('语言代码已存在')
      return
    }
    setLanguages((current) => [...current, language])
    setOpen(false)
  }

  function patch(code: string, values: Partial<I18nLanguage>) {
    setLanguages((current) => current.map((item) => {
      if (values.is_default) return { ...item, is_default: item.code === code, enabled: item.code === code ? true : item.enabled }
      return item.code === code ? { ...item, ...values } : item
    }))
  }

  async function save() {
    if (!languages.some((language) => language.is_default)) {
      message.error('请设置一个默认语言')
      return
    }
    setSaving(true)
    try {
      const result = await updateI18nSettings({ languages })
      setLanguages(result.languages)
      message.success('国际化设置已保存')
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setSaving(false)
    }
  }

  const columns = [
    // 语言设置使用 code 作为稳定业务标识，作为该配置表的 ID 展示。
    { title: 'ID', dataIndex: 'code', width: 90 },
    {
      title: '语言', dataIndex: 'name', width: 230,
      render: (_: string, row: I18nLanguage) => <Space>
        <span style={{ fontSize: 22 }}>{row.enabled ? '🌐' : '◌'}</span>
        <span><Typography.Text strong>{row.native_name}</Typography.Text><br /><Typography.Text type="secondary">{row.name}</Typography.Text></span>
      </Space>,
    },
    { title: '代码', dataIndex: 'code', width: 110, render: (value: string) => <Tag color="blue">{value}</Tag> },
    {
      title: '排序', dataIndex: 'sort_order', width: 120,
      render: (value: number, row: I18nLanguage) => <InputNumber min={0} value={value} onChange={(next) => patch(row.code, { sort_order: next || 0 })} />,
    },
    {
      title: '默认语言', dataIndex: 'is_default', width: 120,
      render: (value: boolean, row: I18nLanguage) => <Switch checked={value} checkedChildren="默认" onChange={(checked) => checked && patch(row.code, { is_default: true })} />,
    },
    {
      title: '启用', dataIndex: 'enabled', width: 100,
      render: (value: boolean, row: I18nLanguage) => <Switch checked={value} disabled={row.is_default} onChange={(checked) => patch(row.code, { enabled: checked })} />,
    },
    {
      title: '操作', fixed: 'right' as const, width: 90,
      render: (_: unknown, row: I18nLanguage) => <Popconfirm title="移除此语言？" description="已有该语言内容不会被删除。" disabled={row.is_default} onConfirm={() => setLanguages((current) => current.filter((item) => item.code !== row.code))}>
        <Button danger type="text" icon={<DeleteOutlined />} disabled={row.is_default}>移除</Button>
      </Popconfirm>,
    },
  ]

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    <div className="content-editor-header">
      <div>
        <Space><GlobalOutlined style={{ color: '#1677ff', fontSize: 22 }} /><Typography.Title level={4} style={{ margin: 0 }}>国际化设置</Typography.Title></Space>
        <Typography.Text type="secondary">管理全站可用语言。关闭语言后，新内容将不再提供该语言选项。</Typography.Text>
      </div>
      <Space>
        <Button icon={<PlusOutlined />} onClick={addLanguage}>添加语言</Button>
        <Button type="primary" icon={<SaveOutlined />} loading={saving} onClick={save}>保存设置</Button>
      </Space>
    </div>
    <Alert showIcon type="info" message="默认语言始终保持启用；关闭或移除语言不会删除该语言已有的博客与 Knowledge 内容。" />
    <Card loading={loading} styles={{ body: { padding: 0 } }}>
      <div className="responsive-table"><Table<I18nLanguage> rowKey="code" columns={columns} dataSource={languages} pagination={false} scroll={{ x: 820 }} /></div>
    </Card>
    <Modal title="添加语言" open={open} onOk={confirmAdd} onCancel={() => setOpen(false)} afterOpenChange={initializeForm} okText="添加" destroyOnHidden>
      <Form form={form} layout="vertical">
        <Form.Item name="code" label="语言代码" rules={[{ required: true }, { pattern: /^[a-z]{2,3}(?:-[A-Z]{2})?$/, message: '例如 en、zh-CN、pt-BR' }]}><Input placeholder="zh-CN" /></Form.Item>
        <Form.Item name="name" label="英文名称" rules={[{ required: true }]}><Input placeholder="Simplified Chinese" /></Form.Item>
        <Form.Item name="native_name" label="本地名称" rules={[{ required: true }]}><Input placeholder="简体中文" /></Form.Item>
        <Form.Item name="sort_order" label="排序"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
        <Form.Item name="enabled" label="添加后启用" valuePropName="checked"><Switch /></Form.Item>
      </Form>
    </Modal>
  </Space>
}
