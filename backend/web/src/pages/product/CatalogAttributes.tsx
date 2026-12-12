import { useEffect, useState } from 'react'
import { Button, Card, Col, Form, Input, InputNumber, Modal, Popconfirm, Row, Select, Space, Tabs, Typography, message } from 'antd'
import { useNavigate } from 'react-router-dom'
import type { I18nLanguage } from '../../api/system'
import { Table } from '../../components/ResizableTable'
import { attributePage, categories, deleteAttribute, enabledCatalogLanguages, saveAttribute, translated, updateCatalogListField, type Attribute, type AttributeValue, type CatalogListParams, type Category } from '../../api/catalog'
import { languageLabel, orderedTranslations } from './catalogForm'
import { ListSortInput, ListStatusSwitch } from './CatalogListFields'

function formValue(row: Attribute | undefined, languages: I18nLanguage[]): Partial<Attribute> {
  if (!row) return {
    category_id: null, code: '', status: 'active', sort_order: 0, values: [],
    translations: orderedTranslations(undefined, languages, locale => ({ locale, name: '' })),
  }
  return {
    ...row,
    translations: orderedTranslations(row.translations, languages, locale => ({ locale, name: '' })),
    values: row.values.map(value => ({
      ...value,
      translations: orderedTranslations(value.translations, languages, locale => ({ locale, label: '' })),
    })),
  }
}

export default function CatalogAttributes() {
  const nav = useNavigate()
  const [rows, setRows] = useState<Attribute[]>([])
  const [cats, setCats] = useState<Category[]>([])
  const [total, setTotal] = useState(0)
  const [params, setParams] = useState<CatalogListParams>({ sort_by: 'id', sort_order: 'desc', page: 1, size: 10 })
  const [query, setQuery] = useState('')
  const [languages, setLanguages] = useState<I18nLanguage[]>([])
  const [activeLanguage, setActiveLanguage] = useState('en')
  const [editing, setEditing] = useState<Partial<Attribute> | null>(null)
  const [saving, setSaving] = useState(false)
  const [form] = Form.useForm<Partial<Attribute>>()
  const load = async () => {
    const result = await attributePage(params)
    setRows(result.list)
    setTotal(result.total)
  }

  useEffect(() => {
    let active = true
    void attributePage(params).then(result => { if (active) { setRows(result.list); setTotal(result.total) } })
      .catch(error => { if (active) message.error((error as Error).message) })
    return () => { active = false }
  }, [params])
  useEffect(() => {
    void enabledCatalogLanguages().then(setLanguages).catch(error => message.error((error as Error).message))
    void categories().then(setCats).catch(error => message.error((error as Error).message))
  }, [])
  const sortColumn = (key: string) => ({
    key, sorter: true,
    sortOrder: params.sort_by === key ? (params.sort_order === 'asc' ? 'ascend' as const : 'descend' as const) : null,
  })
  const update = async (id: number, value: { status?: string; sort_order?: number }) => {
    await updateCatalogListField('attributes', id, value)
    await load()
  }

  const open = (row?: Attribute) => {
    const value = formValue(row, languages)
    form.resetFields()
    form.setFieldsValue(value)
    setActiveLanguage('en')
    setEditing(value)
  }

  const save = async () => {
    setSaving(true)
    try {
      await form.validateFields()
      const value = form.getFieldsValue(true) as Partial<Attribute>
      const enabledCodes = new Set(languages.map(language => language.code))
      value.translations = value.translations?.filter(translation =>
        translation.locale === 'en' || !enabledCodes.has(translation.locale) || translation.name?.trim())
      value.values = value.values?.map((item, index) => ({
        ...item,
        sort_order: index,
        translations: item.translations?.filter(translation =>
          translation.locale === 'en' || !enabledCodes.has(translation.locale) || translation.label?.trim()) ?? [],
      }))
      await saveAttribute({ ...editing, ...value })
      setEditing(null)
      await load()
      message.success('已保存')
    } catch (error) {
      if (error && typeof error === 'object' && 'errorFields' in error) setActiveLanguage('en')
      else message.error((error as Error).message)
    } finally {
      setSaving(false)
    }
  }

  return <Card title="产品参数" extra={<Space><Button onClick={() => nav('/product/products')}>返回商品</Button><Button type="primary" disabled={languages.length === 0} onClick={() => open()}>新增参数</Button></Space>}>
    <Space wrap style={{ marginBottom: 16 }}>
      <Input.Search placeholder="参数名称 / 代码" value={query} onChange={event => setQuery(event.target.value)} onSearch={value => { const q = value.trim(); if ((params.q || '') === q && params.page === 1) void load().catch(error => message.error((error as Error).message)); else setParams(current => ({ ...current, q, page: 1 })) }} style={{ width: 240 }} />
      <Select allowClear placeholder="适用类目" value={params.category_id} showSearch optionFilterProp="label" style={{ width: 190 }} options={[{ value: 'global', label: '全局参数' }, ...cats.map(category => ({ value: category.id, label: translated(category.translations, 'en') }))]} onChange={value => setParams(current => ({ ...current, category_id: value, page: 1 }))} />
      <Select allowClear placeholder="状态" value={params.status} style={{ width: 120 }} options={[{ value: 'active', label: '启用' }, { value: 'disabled', label: '停用' }]} onChange={value => setParams(current => ({ ...current, status: value, page: 1 }))} />
      <Button onClick={() => { setQuery(''); setParams(current => ({ sort_by: 'id', sort_order: 'desc', page: 1, size: current.size })) }}>重置</Button>
    </Space>
    <Table rowKey="id" dataSource={rows} scroll={{ x: 900 }} pagination={{ current: params.page, pageSize: params.size, total, showSizeChanger: true, pageSizeOptions: ['10', '20', '50', '100'], showTotal: count => `共 ${count} 条` }} onChange={(pagination, _, sorter, extra) => {
      const selected = Array.isArray(sorter) ? sorter[0] : sorter
      setParams(current => ({ ...current, page: extra.action === 'sort' ? 1 : pagination.current, size: pagination.pageSize, sort_by: selected.order ? String(selected.columnKey) : 'id', sort_order: selected.order === 'ascend' ? 'asc' : 'desc' }))
    }} columns={[
      { title: 'ID', dataIndex: 'id', width: 90, ...sortColumn('id') },
      { title: '参数', ...sortColumn('name'), render: (_, row) => translated(row.translations, 'en') },
      { title: '代码', dataIndex: 'code', ...sortColumn('code') },
      { title: '适用类目', ...sortColumn('category'), render: (_, row) => row.category_id == null ? '全局' : translated(cats.find(category => category.id === row.category_id)?.translations, 'en') || `#${row.category_id}` },
      { title: '值数量', ...sortColumn('value_count'), render: (_, row) => row.values.length },
      { title: '排序', ...sortColumn('sort_order'), render: (_, row) => <ListSortInput value={row.sort_order} onSave={value => update(row.id, { sort_order: value })} /> },
      { title: '状态', ...sortColumn('status'), render: (_, row) => <ListStatusSwitch status={row.status} activeLabel="启用" inactiveLabel="停用" onSave={status => update(row.id, { status })} /> },
      { title: '操作', render: (_, row) => <Space><Button disabled={languages.length === 0} onClick={() => open(row)}>编辑</Button><Popconfirm title="删除参数及所有值？" onConfirm={async () => { try { await deleteAttribute(row.id); await load() } catch (error) { message.error((error as Error).message) } }}><Button danger>删除</Button></Popconfirm></Space> },
    ]} />
    <Modal title={editing?.id ? '编辑参数' : '新增参数'} open={!!editing} onCancel={() => setEditing(null)} onOk={save} okButtonProps={{ loading: saving }} width={780} destroyOnHidden>
      <Form form={form} layout="vertical">
        <Tabs size="small" activeKey={activeLanguage} onChange={setActiveLanguage} items={languages.map(language => ({ key: language.code, label: languageLabel(language) }))} style={{ marginBottom: 4 }} />
        <Row gutter={12}>
          <Col xs={24} sm={12} md={8}>
            <Form.Item name="category_id" label="适用类目" extra="留空为全局参数；选择类目后，该参数和值只用于该类目。" style={{ marginBottom: 12 }}><Select allowClear showSearch optionFilterProp="label" placeholder="全局（所有类目）" options={cats.map(category => ({ value: category.id, label: translated(category.translations, 'en') }))} /></Form.Item>
          </Col>
          <Col xs={24} sm={12} md={8}>
            {languages.map((language, index) => <div key={language.code} style={{ display: activeLanguage === language.code ? 'block' : 'none' }}>
              <Form.Item name={['translations', index, 'locale']} hidden><Input /></Form.Item>
              <Form.Item name={['translations', index, 'name']} label="参数名称" rules={language.code === 'en' ? [{ required: true, message: '请输入英文参数名称' }] : []} style={{ marginBottom: 12 }}><Input placeholder={language.code === 'en' ? '例如 Material' : undefined} /></Form.Item>
            </div>)}
          </Col>
          <Col xs={24} sm={12} md={8}>
            <Form.Item name="code" label="参数代码（通用）" rules={[{ required: true, message: '请输入参数代码' }]} style={{ marginBottom: 12 }}><Input placeholder="material" /></Form.Item>
          </Col>
          <Col xs={12} sm={12} md={4}>
            <Form.Item name="sort_order" label="排序" style={{ marginBottom: 12 }}><InputNumber style={{ width: '100%' }} /></Form.Item>
          </Col>
          <Col xs={12} sm={12} md={4}>
            <Form.Item name="status" label="状态" style={{ marginBottom: 12 }}><Select options={[{ value: 'active', label: '启用' }, { value: 'disabled', label: '停用' }]} /></Form.Item>
          </Col>
        </Row>
        <Form.List name="values">{(fields, { add, remove, move }) => <>
          <Space style={{ width: '100%', justifyContent: 'space-between', margin: '4px 0 10px' }}>
            <Space size={8}><Typography.Text strong>参数值</Typography.Text><Typography.Text type="secondary">同一行的代码与各语言文字对应</Typography.Text></Space>
            <Button size="small" onClick={() => add({
              code: '', sort_order: fields.length,
              translations: languages.map(language => ({ locale: language.code, label: '' })),
            } as Partial<AttributeValue>)}>添加参数值</Button>
          </Space>
          {fields.map((field, index) => <div key={field.key} style={{ border: '1px solid #f0f0f0', borderRadius: 8, padding: '8px 12px 0', marginBottom: 8 }}>
            <Space style={{ width: '100%', justifyContent: 'space-between', marginBottom: 4 }}>
              <Typography.Text strong>值 {index + 1}</Typography.Text>
              <Space size="small">
              <Button size="small" disabled={index === 0} onClick={() => move(index, index - 1)}>↑</Button>
              <Button size="small" disabled={index === fields.length - 1} onClick={() => move(index, index + 1)}>↓</Button>
              <Button size="small" danger onClick={() => remove(field.name)}>移除</Button>
              </Space>
            </Space>
              <Row gutter={12}>
                <Col xs={24} sm={14}>
                  {languages.map((language, languageIndex) => <div key={language.code} style={{ display: activeLanguage === language.code ? 'block' : 'none' }}>
                    <Form.Item name={[field.name, 'translations', languageIndex, 'locale']} hidden><Input /></Form.Item>
                    <Form.Item name={[field.name, 'translations', languageIndex, 'label']} label="显示文字" rules={language.code === 'en' ? [{ required: true, message: '请输入英文参数值' }] : []} style={{ marginBottom: 12 }}><Input placeholder={language.code === 'en' ? '例如 Cotton' : undefined} /></Form.Item>
                  </div>)}
                </Col>
                <Col xs={24} sm={10}>
                  <Form.Item name={[field.name, 'code']} label="值代码（通用）" rules={[{ required: true, message: '请输入值代码' }]} style={{ marginBottom: 12 }}><Input placeholder="cotton" /></Form.Item>
                </Col>
              </Row>
          </div>)}
        </>}</Form.List>
      </Form>
    </Modal>
  </Card>
}
