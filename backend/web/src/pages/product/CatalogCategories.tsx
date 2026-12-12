import { useEffect, useState } from 'react'
import { Button, Card, Checkbox, Col, Form, Image, Input, InputNumber, Modal, Popconfirm, Row, Select, Space, Tabs, message } from 'antd'
import type { I18nLanguage } from '../../api/system'
import { Table } from '../../components/ResizableTable'
import FilePicker from '../../components/FilePicker'
import { adminFilePreviewURL, publicFileURL } from '../../lib/fileUrl'
import { categories, categoryPage, deleteCategory, enabledCatalogLanguages, saveCategory, translated, updateCatalogListField, type CatalogListParams, type Category, type Translation } from '../../api/catalog'
import { languageLabel, orderedTranslations } from './catalogForm'
import { ListSortInput, ListStatusSwitch } from './CatalogListFields'

function formValue(row: Category | undefined, languages: I18nLanguage[]): Partial<Category> {
  return row ? {
    ...row,
    translations: orderedTranslations(row.translations, languages, locale => ({ locale, name: '' })),
  } : {
    slug: '', parent_id: null, image_url: '', pinned: false, sort_order: 0, status: 'active',
    translations: orderedTranslations(undefined, languages, locale => ({ locale, name: '' })),
  }
}

function hasContent(translation: Translation) {
  return [translation.name, translation.description, translation.meta_title, translation.meta_description, translation.image_alt]
    .some(value => value?.trim())
}

export default function CatalogCategories() {
  const [rows, setRows] = useState<Category[]>([])
  const [allCategories, setAllCategories] = useState<Category[]>([])
  const [total, setTotal] = useState(0)
  const [params, setParams] = useState<CatalogListParams>({ sort_by: 'id', sort_order: 'desc', page: 1, size: 10 })
  const [query, setQuery] = useState('')
  const [languages, setLanguages] = useState<I18nLanguage[]>([])
  const [activeLanguage, setActiveLanguage] = useState('en')
  const [editing, setEditing] = useState<Partial<Category> | null>(null)
  const [saving, setSaving] = useState(false)
  const [form] = Form.useForm<Partial<Category>>()
  const imageURL = Form.useWatch('image_url', { form, preserve: true })
  const load = async () => {
    const result = await categoryPage(params)
    setRows(result.list)
    setTotal(result.total)
  }
  const refreshAfterMutation = async () => {
    await Promise.all([load(), categories().then(setAllCategories)])
  }

  useEffect(() => {
    let active = true
    void categoryPage(params).then(result => { if (active) { setRows(result.list); setTotal(result.total) } })
      .catch(error => { if (active) message.error((error as Error).message) })
    return () => { active = false }
  }, [params])
  useEffect(() => {
    void categories().then(setAllCategories).catch(error => message.error((error as Error).message))
  }, [])
  useEffect(() => {
    void enabledCatalogLanguages().then(setLanguages).catch(error => message.error((error as Error).message))
  }, [])
  const sortColumn = (key: string) => ({
    key, sorter: true,
    sortOrder: params.sort_by === key ? (params.sort_order === 'asc' ? 'ascend' as const : 'descend' as const) : null,
  })
  const update = async (id: number, value: { status?: string; sort_order?: number }) => {
    await updateCatalogListField('categories', id, value)
    await load()
  }

  const open = (row?: Category) => {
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
      const value = form.getFieldsValue(true) as Partial<Category>
      const enabledCodes = new Set(languages.map(language => language.code))
      for (const translation of value.translations ?? []) {
        if (enabledCodes.has(translation.locale) && hasContent(translation) && !translation.name?.trim()) {
          setActiveLanguage(translation.locale)
          throw new Error(`请填写 ${translation.locale.toUpperCase()} 类目名称`)
        }
      }
      value.translations = value.translations?.filter(translation =>
        translation.locale === 'en' || !enabledCodes.has(translation.locale) || hasContent(translation))
      await saveCategory({ ...editing, ...value })
      setEditing(null)
      await refreshAfterMutation()
      message.success('已保存')
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setSaving(false)
    }
  }

  return <Card title="商品类目" extra={<Button type="primary" disabled={languages.length === 0} onClick={() => open()}>新增类目</Button>}>
    <Space wrap style={{ marginBottom: 16 }}>
      <Input.Search placeholder="名称 / Slug" value={query} onChange={event => setQuery(event.target.value)} onSearch={value => { const q = value.trim(); if ((params.q || '') === q && params.page === 1) void load().catch(error => message.error((error as Error).message)); else setParams(current => ({ ...current, q, page: 1 })) }} style={{ width: 240 }} />
      <Select allowClear placeholder="状态" value={params.status} style={{ width: 120 }} options={[{ value: 'active', label: '上架' }, { value: 'disabled', label: '下架' }]} onChange={value => setParams(current => ({ ...current, status: value, page: 1 }))} />
      <Select allowClear placeholder="置顶" value={params.pinned} style={{ width: 110 }} options={[{ value: true, label: '是' }, { value: false, label: '否' }]} onChange={value => setParams(current => ({ ...current, pinned: value, page: 1 }))} />
      <Button onClick={() => { setQuery(''); setParams(current => ({ sort_by: 'id', sort_order: 'desc', page: 1, size: current.size })) }}>重置</Button>
    </Space>
    <Table rowKey="id" dataSource={rows} scroll={{ x: 1000 }} pagination={{ current: params.page, pageSize: params.size, total, showSizeChanger: true, pageSizeOptions: ['10', '20', '50', '100'], showTotal: count => `共 ${count} 条` }} onChange={(pagination, _, sorter, extra) => {
      const selected = Array.isArray(sorter) ? sorter[0] : sorter
      setParams(current => ({ ...current, page: extra.action === 'sort' ? 1 : pagination.current, size: pagination.pageSize, sort_by: selected.order ? String(selected.columnKey) : 'id', sort_order: selected.order === 'ascend' ? 'asc' : 'desc' }))
    }} columns={[
      { title: 'ID', dataIndex: 'id', width: 90, ...sortColumn('id') },
      { title: '图片', width: 90, ...sortColumn('image'), render: (_, row) => row.image_url ? <Image src={publicFileURL(row.image_url)} width={54} /> : null },
      { title: 'English name', ...sortColumn('name'), render: (_, row) => translated(row.translations, 'en') },
      { title: 'Slug', dataIndex: 'slug', ...sortColumn('slug') },
      { title: '上级', ...sortColumn('parent'), render: (_, row) => translated(allCategories.find(category => category.id === row.parent_id)?.translations, 'en') || '—' },
      { title: '置顶', ...sortColumn('pinned'), render: (_, row) => row.pinned ? '是' : '否' },
      { title: '排序', ...sortColumn('sort_order'), render: (_, row) => <ListSortInput value={row.sort_order} onSave={value => update(row.id, { sort_order: value })} /> },
      { title: '状态', ...sortColumn('status'), render: (_, row) => <ListStatusSwitch status={row.status} onSave={status => update(row.id, { status })} /> },
      { title: '操作', render: (_, row) => <Space><Button disabled={languages.length === 0} onClick={() => open(row)}>编辑</Button><Popconfirm title="删除该类目？" onConfirm={async () => { try { await deleteCategory(row.id); await refreshAfterMutation() } catch (error) { message.error((error as Error).message) } }}><Button danger>删除</Button></Popconfirm></Space> },
    ]} />
    <Modal title={editing?.id ? '编辑类目' : '新增类目'} open={!!editing} onCancel={() => setEditing(null)} onOk={save} okButtonProps={{ loading: saving }} destroyOnHidden width={860}>
      <Form form={form} layout="vertical" className="catalog-compact-form">
        <Card title="基础信息" size="small">
          <Row gutter={12}>
            <Col xs={24} sm={12} lg={8}><Form.Item name="slug" label="Slug" rules={[{ required: true }]}><Input /></Form.Item></Col>
              <Col xs={24} sm={12} lg={8}><Form.Item name="parent_id" label="上级类目"><Select allowClear options={allCategories.filter(row => row.id !== editing?.id).map(row => ({ value: row.id, label: translated(row.translations, activeLanguage) }))} /></Form.Item></Col>
            <Col xs={24} sm={12} lg={8}><Form.Item label="类目图片">
              <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                <div style={{ flex: 1, minWidth: 0 }}><Form.Item name="image_url" noStyle><FilePicker accept="image/*" maxSize={10} /></Form.Item></div>
                {imageURL && <Image src={adminFilePreviewURL(imageURL)} width={48} height={48} style={{ objectFit: 'cover', borderRadius: 6 }} />}
              </div>
            </Form.Item></Col>
            <Col xs={12} sm={8}><Form.Item name="sort_order" label="排序"><InputNumber style={{ width: '100%' }} /></Form.Item></Col>
            <Col xs={12} sm={8}><Form.Item name="status" label="状态"><Select options={[{ value: 'active', label: '上架' }, { value: 'disabled', label: '下架' }]} /></Form.Item></Col>
            <Col xs={12} sm={8}><Form.Item name="pinned" valuePropName="checked" label="置顶"><Checkbox /></Form.Item></Col>
          </Row>
        </Card>
        <Tabs activeKey={activeLanguage} onChange={setActiveLanguage} items={languages.map(language => ({ key: language.code, label: languageLabel(language) }))} style={{ marginTop: 12 }} />
        {languages.map((language, index) => <div key={language.code} style={{ display: activeLanguage === language.code ? 'block' : 'none' }}>
          <Card title={`多语言内容 · ${languageLabel(language)}`} size="small">
            <Form.Item name={['translations', index, 'locale']} hidden><Input /></Form.Item>
            <Row gutter={16}>
              <Col xs={24} md={12}>
                <Form.Item name={['translations', index, 'name']} label="类目名称" rules={language.code === 'en' ? [{ required: true, message: '请输入英文类目名称' }] : []}><Input /></Form.Item>
                <Form.Item name={['translations', index, 'description']} label="描述"><Input.TextArea rows={4} /></Form.Item>
                <Form.Item name={['translations', index, 'image_alt']} label="图片说明"><Input /></Form.Item>
              </Col>
              <Col xs={24} md={12}>
                <Form.Item name={['translations', index, 'meta_title']} label="SEO 标题"><Input /></Form.Item>
                <Form.Item name={['translations', index, 'meta_description']} label="SEO 描述"><Input.TextArea rows={3} /></Form.Item>
              </Col>
            </Row>
          </Card>
        </div>)}
      </Form>
    </Modal>
  </Card>
}
