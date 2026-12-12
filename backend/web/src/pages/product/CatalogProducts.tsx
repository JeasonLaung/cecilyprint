import { useEffect, useState } from 'react'
import { Button, Card, Checkbox, Col, Form, Image, Input, InputNumber, Modal, Popconfirm, Row, Select, Space, Tabs, message } from 'antd'
import { Table } from '../../components/ResizableTable'
import { useNavigate, useParams } from 'react-router-dom'
import type { I18nLanguage } from '../../api/system'
import FilePicker from '../../components/FilePicker'
import RichTextEditor from '../../components/RichTextEditor'
import { adminFilePreviewURL, publicFileURL } from '../../lib/fileUrl'
import { attributes, categories, deleteProduct, enabledCatalogLanguages, primaryImage, product, productPage, saveAttribute, saveProduct, translated, updateCatalogListField, type Attribute, type AttributeValue, type Category, type CatalogListParams, type Product, type ProductImage, type Translation } from '../../api/catalog'
import { languageLabel, orderedTranslations } from './catalogForm'
import { ListSortInput, ListStatusSwitch } from './CatalogListFields'

function emptyImage(languages: I18nLanguage[]): ProductImage {
  return { url: '', sort_order: 0, translations: languages.map(language => ({ locale: language.code, alt: '' })) }
}

function formValue(row: Product | undefined, languages: I18nLanguage[]): Partial<Product> {
  const translations = orderedTranslations(row?.translations, languages, locale => ({ locale, name: '' }))
  const images = row?.images?.map(image => ({
    ...image,
    translations: orderedTranslations(image.translations, languages, locale => ({ locale, alt: '' })),
  })) ?? []
  const selectedImageIndex = images.findIndex(image => image.id === row?.primary_image_id)
  return row ? {
    ...row,
    translations,
    images,
    primary_image_index: selectedImageIndex >= 0 ? selectedImageIndex : images.length > 0 ? 0 : null,
  } : {
    status: 'draft', unit: 'piece', moq: null, unit_price: null,
    pinned: false, sort_order: 0, images, attribute_values: [], translations,
    primary_image_index: null,
  }
}

function keepText(translation: Translation, enabledCodes: Set<string>) {
  return translation.locale === 'en' || !enabledCodes.has(translation.locale) ||
    Boolean([translation.name, translation.summary, translation.description, translation.meta_title, translation.meta_description].some(value => value?.trim()))
}

type NewParameterForm = { name: string; code: string; attribute_id?: number; values: { label: string; code: string }[] }

export function CatalogProducts() {
  const [rows, setRows] = useState<Product[]>([])
  const [total, setTotal] = useState(0)
  const [cats, setCats] = useState<Category[]>([])
  const [params, setParams] = useState<CatalogListParams>({ sort_by: 'id', sort_order: 'desc', page: 1, size: 10 })
  const [query, setQuery] = useState('')
  const [currency, setCurrency] = useState('')
  const nav = useNavigate()
  const load = async () => {
    const result = await productPage(params)
    setRows(result.list)
    setTotal(result.total)
  }
  useEffect(() => {
    let active = true
    void productPage(params).then(result => { if (active) { setRows(result.list); setTotal(result.total) } })
      .catch(error => { if (active) message.error((error as Error).message) })
    return () => { active = false }
  }, [params])
  useEffect(() => {
    void categories().then(setCats).catch(error => message.error((error as Error).message))
    fetch('/api/public/site').then(response => response.json()).then(body => {
      if (body.data?.default_currency) setCurrency(body.data.default_currency)
    }).catch(() => message.error('读取站点币种失败'))
  }, [])
  const sortColumn = (key: string) => ({
    key, sorter: true,
    sortOrder: params.sort_by === key ? (params.sort_order === 'asc' ? 'ascend' as const : 'descend' as const) : null,
  })
  const update = async (id: number, value: { status?: string; sort_order?: number }) => {
    await updateCatalogListField('products', id, value)
    await load()
  }
  return <Card title="商品" extra={<Space><Button onClick={() => nav('/product/attributes')}>管理参数</Button><Button type="primary" onClick={() => nav('/product/products/new')}>新增商品</Button></Space>}>
    <Space wrap style={{ marginBottom: 16 }}>
      <Input.Search placeholder="名称 / SKU / Slug" value={query} onChange={event => setQuery(event.target.value)} onSearch={value => { const q = value.trim(); if ((params.q || '') === q && params.page === 1) void load().catch(error => message.error((error as Error).message)); else setParams(current => ({ ...current, q, page: 1 })) }} style={{ width: 240 }} />
      <Select allowClear placeholder="类目" value={params.category_id} showSearch optionFilterProp="label" style={{ width: 180 }} options={cats.map(category => ({ value: category.id, label: translated(category.translations, 'en') }))} onChange={value => setParams(current => ({ ...current, category_id: value, page: 1 }))} />
      <Select allowClear placeholder="状态" value={params.status} style={{ width: 120 }} options={[{ value: 'active', label: '上架' }, { value: 'draft', label: '草稿' }, { value: 'disabled', label: '下架' }]} onChange={value => setParams(current => ({ ...current, status: value, page: 1 }))} />
      <Select allowClear placeholder="置顶" value={params.pinned} style={{ width: 110 }} options={[{ value: true, label: '是' }, { value: false, label: '否' }]} onChange={value => setParams(current => ({ ...current, pinned: value, page: 1 }))} />
      <Button onClick={() => { setQuery(''); setParams(current => ({ sort_by: 'id', sort_order: 'desc', page: 1, size: current.size })) }}>重置</Button>
    </Space>
    <Table rowKey="id" dataSource={rows} scroll={{ x: 1250 }} pagination={{ current: params.page, pageSize: params.size, total, showSizeChanger: true, pageSizeOptions: ['10', '20', '50', '100'], showTotal: count => `共 ${count} 条` }} onChange={(pagination, _, sorter, extra) => {
      const selected = Array.isArray(sorter) ? sorter[0] : sorter
      setParams(current => ({ ...current, page: extra.action === 'sort' ? 1 : pagination.current, size: pagination.pageSize, sort_by: selected.order ? String(selected.columnKey) : 'id', sort_order: selected.order === 'ascend' ? 'asc' : 'desc' }))
    }} columns={[
      { title: 'ID', dataIndex: 'id', width: 90, ...sortColumn('id') },
      { title: '主图', width: 90, ...sortColumn('image'), render: (_, row) => { const image = primaryImage(row); return image ? <Image src={publicFileURL(image.url)} width={58} /> : null } },
      { title: 'English name', ...sortColumn('name'), render: (_, row) => translated(row.translations, 'en') },
      { title: 'SKU', dataIndex: 'sku', ...sortColumn('sku') },
      { title: '类目', ...sortColumn('category'), render: (_, row) => translated(row.category?.translations, 'en') },
      { title: 'MOQ', ...sortColumn('moq'), render: (_, row) => row.moq ?? '使用全站 MOQ' },
      { title: '单价', ...sortColumn('unit_price'), render: (_, row) => row.unit_price == null ? '询价' : currency ? new Intl.NumberFormat('en-US', { style: 'currency', currency }).format(row.unit_price) : '币种未加载' },
      { title: '置顶', ...sortColumn('pinned'), render: (_, row) => row.pinned ? '是' : '否' },
      { title: '排序', ...sortColumn('sort_order'), render: (_, row) => <ListSortInput value={row.sort_order} onSave={value => update(row.id, { sort_order: value })} /> },
      { title: '状态', ...sortColumn('status'), render: (_, row) => <ListStatusSwitch status={row.status} onSave={status => update(row.id, { status })} /> },
      { title: '操作', render: (_, row) => <Space><Button onClick={() => nav(`/product/products/${row.id}`)}>编辑</Button><Popconfirm title="删除该商品？" onConfirm={async () => { try { await deleteProduct(row.id); await load() } catch (error) { message.error((error as Error).message) } }}><Button danger>删除</Button></Popconfirm></Space> },
    ]} />
  </Card>
}

export function CatalogProductEditor({ mode }: { mode: 'create' | 'edit' }) {
  const { id } = useParams()
  const nav = useNavigate()
  const [form] = Form.useForm<Partial<Product>>()
  const [parameterForm] = Form.useForm<NewParameterForm>()
  const [cats, setCats] = useState<Category[]>([])
  const [attrs, setAttrs] = useState<Attribute[]>([])
  const [languages, setLanguages] = useState<I18nLanguage[]>([])
  const [activeLanguage, setActiveLanguage] = useState('en')
  const [currency, setCurrency] = useState('')
  const [ready, setReady] = useState(false)
  const [saving, setSaving] = useState(false)
  const [parameterMode, setParameterMode] = useState<'attribute' | 'value' | null>(null)
  const [savingParameter, setSavingParameter] = useState(false)
  const images: ProductImage[] = Form.useWatch('images', form) ?? []
  const selectedCategoryID: number | undefined = Form.useWatch('category_id', form)
  const availableAttributes = attrs.filter(attribute => attribute.category_id == null || attribute.category_id === selectedCategoryID)

  const openParameter = (mode: 'attribute' | 'value') => {
    parameterForm.resetFields()
    parameterForm.setFieldsValue({ name: '', code: '', attribute_id: undefined, values: [{ label: '', code: '' }] })
    setParameterMode(mode)
  }
  const saveParameter = async () => {
    if (!selectedCategoryID || !parameterMode) return
    setSavingParameter(true)
    try {
      const input = await parameterForm.validateFields()
      let attributeID: number
      let newValueCodes: string[]
      if (parameterMode === 'attribute') {
        newValueCodes = input.values.map(value => value.code.trim())
        if (new Set(newValueCodes).size !== newValueCodes.length) throw new Error('同一参数下的值代码不能重复')
        const saved = await saveAttribute({
          category_id: selectedCategoryID, code: input.code.trim(), status: 'active', sort_order: 0,
          translations: [{ locale: 'en', name: input.name.trim() }],
          values: input.values.map((value, index) => ({ id: 0, attribute_id: 0, code: value.code.trim(), sort_order: index, translations: [{ locale: 'en', label: value.label.trim() }] })),
        })
        attributeID = saved.id
      } else {
        const existing = attrs.find(attribute => attribute.id === input.attribute_id)
        if (!existing || !availableAttributes.some(attribute => attribute.id === existing.id && attribute.status === 'active')) throw new Error('请选择当前类目已启用的参数')
        const code = input.values[0].code.trim()
        if (existing.values.some(value => value.code === code)) throw new Error('该参数值代码已存在')
        newValueCodes = [code]
        await saveAttribute({
          ...existing,
          values: [...existing.values, { id: 0, attribute_id: existing.id, code, sort_order: existing.values.length, translations: [{ locale: 'en', label: input.values[0].label.trim() }] } as AttributeValue],
        })
        attributeID = existing.id
      }
      const fresh = await attributes()
      setAttrs(fresh)
      const savedAttribute = fresh.find(attribute => attribute.id === attributeID)
      const newValues = savedAttribute?.values.filter(value => newValueCodes.includes(value.code)) ?? []
      if (newValues.length !== newValueCodes.length) throw new Error('参数已保存，但读取新参数值失败，请刷新页面后选择')
      const current: Product['attribute_values'] = form.getFieldValue('attribute_values') ?? []
      form.setFieldValue('attribute_values', [...current, ...newValues.map(value => ({ attribute_id: attributeID, value_id: value.id, sort_order: current.length }))])
      setParameterMode(null)
      message.success('参数值已创建并添加到当前商品')
    } catch (error) {
      if (!error || typeof error !== 'object' || !('errorFields' in error)) message.error((error as Error).message)
    } finally {
      setSavingParameter(false)
    }
  }

  useEffect(() => {
    let cancelled = false
    setReady(false)
    form.resetFields()
    void (async () => {
      try {
        const [categoryRows, attributeRows, enabledLanguages, siteResponse] = await Promise.all([
          categories(), attributes(), enabledCatalogLanguages(), fetch('/api/public/site'),
        ])
        if (!siteResponse.ok) throw new Error('读取站点币种失败')
        const site = await siteResponse.json()
        const siteCurrency = site.data?.default_currency
        if (!siteCurrency) throw new Error('站点币种尚未配置')
        let row: Product | undefined
        if (mode === 'edit') {
          const productID = Number(id)
          if (!Number.isSafeInteger(productID) || productID < 1) throw new Error('商品 ID 无效')
          row = await product(productID)
        }
        if (cancelled) return
        setCats(categoryRows)
        setAttrs(attributeRows)
        setLanguages(enabledLanguages)
        setActiveLanguage('en')
        setCurrency(siteCurrency)
        form.setFieldsValue(formValue(row, enabledLanguages))
        setReady(true)
      } catch (error) {
        if (!cancelled) message.error((error as Error).message)
      }
    })()
    return () => { cancelled = true }
  }, [form, id, mode])

  const moveImage = (from: number, to: number, move: (from: number, to: number) => void) => {
    const selected = form.getFieldValue('primary_image_index')
    if (selected === from) form.setFieldValue('primary_image_index', to)
    else if (from < to && selected > from && selected <= to) form.setFieldValue('primary_image_index', selected - 1)
    else if (from > to && selected >= to && selected < from) form.setFieldValue('primary_image_index', selected + 1)
    move(from, to)
  }
  const removeImage = (index: number, remove: (index: number) => void) => {
    const selected = form.getFieldValue('primary_image_index')
    if (selected === index) form.setFieldValue('primary_image_index', images.length > 1 ? 0 : null)
    else if (selected > index) form.setFieldValue('primary_image_index', selected - 1)
    remove(index)
  }
  const save = async () => {
    if (!ready) return
    setSaving(true)
    try {
      await form.validateFields()
      const value = form.getFieldsValue(true) as Partial<Product>
      const enabledCodes = new Set(languages.map(language => language.code))
      for (const translation of value.translations ?? []) {
        if (enabledCodes.has(translation.locale) && keepText(translation, enabledCodes) && !translation.name?.trim()) {
          setActiveLanguage(translation.locale)
          throw new Error(`请填写 ${translation.locale.toUpperCase()} 商品名称`)
        }
      }
      value.translations = value.translations?.filter(translation => keepText(translation, enabledCodes))
      value.images = value.images?.map((image, index) => ({
        ...image, sort_order: index,
        translations: image.translations?.filter(translation => translation.locale === 'en' || !enabledCodes.has(translation.locale) || translation.alt?.trim()) ?? [],
      }))
      if (value.images?.length && value.primary_image_index == null) value.primary_image_index = 0
      value.attribute_values = value.attribute_values?.map((item, index) => ({ ...item, sort_order: index }))
      await saveProduct({ ...value, id: mode === 'create' ? undefined : Number(id) })
      message.success('已保存')
      nav('/product/products')
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setSaving(false)
    }
  }

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    <Space><Button onClick={() => nav('/product/products')}>返回</Button><Button type="primary" loading={saving} disabled={!ready} onClick={save}>保存商品</Button></Space>
    {ready && <Form form={form} layout="vertical" className="catalog-compact-form">
      <Card title="基础信息" size="small">
        <Row gutter={12}>
          <Col xs={24} md={8}><Form.Item name="category_id" label="类目" rules={[{ required: true, message: '请选择类目' }]}><Select showSearch optionFilterProp="label" options={cats.map(category => ({ value: category.id, label: translated(category.translations, activeLanguage) }))} onChange={(categoryID: number) => {
            const values: Product['attribute_values'] = form.getFieldValue('attribute_values') ?? []
            form.setFieldValue('attribute_values', values.filter(value => {
              const attribute = attrs.find(item => item.id === value.attribute_id)
              return attribute && (attribute.category_id == null || attribute.category_id === categoryID)
            }))
          }} /></Form.Item></Col>
          <Col xs={24} md={8}><Form.Item name="slug" label="Slug" rules={[{ required: true }]}><Input /></Form.Item></Col>
          <Col xs={24} md={8}><Form.Item name="sku" label="SKU" rules={[{ required: true }]}><Input /></Form.Item></Col>
          <Col xs={12} md={5}><Form.Item name="moq" label="MOQ" extra="留空用全站 MOQ"><InputNumber min={1} precision={0} style={{ width: '100%' }} /></Form.Item></Col>
          <Col xs={12} md={5}><Form.Item name="unit" label="单位"><Input placeholder="piece / carton" /></Form.Item></Col>
          <Col xs={12} md={5}><Form.Item name="unit_price" label={`参考单价（${currency}）`} extra="留空显示询价"><InputNumber min={0} precision={2} style={{ width: '100%' }} /></Form.Item></Col>
          <Col xs={12} md={3}><Form.Item name="sort_order" label="排序"><InputNumber style={{ width: '100%' }} /></Form.Item></Col>
          <Col xs={12} md={4}><Form.Item name="status" label="状态"><Select showSearch optionFilterProp="label" options={[{ value: 'draft', label: '草稿' }, { value: 'active', label: '上架' }, { value: 'disabled', label: '下架' }]} /></Form.Item></Col>
          <Col xs={12} md={2}><Form.Item name="pinned" valuePropName="checked" label="置顶"><Checkbox /></Form.Item></Col>
        </Row>
        <Form.List name="images">{(fields, { add, remove, move }) => <>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 8, borderTop: '1px solid #f0f0f0', paddingTop: 12, marginTop: 4, marginBottom: 8 }}>
            <strong>图片集</strong>
            <Button size="small" onClick={() => { add(emptyImage(languages)); if (fields.length === 0) form.setFieldValue('primary_image_index', 0) }}>添加图片</Button>
          </div>
          {fields.length > 0 && <Form.Item name="primary_image_index" label="主图"><Select showSearch optionFilterProp="label" options={images.map((image, index) => ({ value: index, label: `图片 ${index + 1}${image.url ? ` · ${image.url.split('/').pop()}` : ''}` }))} /></Form.Item>}
          {fields.map((field, index) => <div key={field.key} className="catalog-inline-row">
            <strong>图片 {index + 1}</strong>
            {images[index]?.url && <Image src={adminFilePreviewURL(images[index].url)} width={48} height={48} style={{ objectFit: 'cover', borderRadius: 6 }} />}
            <Form.Item name={[field.name, 'url']} rules={[{ required: true, message: '请选择图片' }]}><FilePicker accept="image/*" maxSize={10} /></Form.Item>
            <Space size="small"><Button size="small" disabled={index === 0} onClick={() => moveImage(index, index - 1, move)}>↑</Button><Button size="small" disabled={index === fields.length - 1} onClick={() => moveImage(index, index + 1, move)}>↓</Button><Button size="small" danger onClick={() => removeImage(field.name, remove)}>移除</Button></Space>
          </div>)}
        </>}</Form.List>
        <Form.List name="attribute_values">{(fields, { add, remove, move }) => <>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 8, borderTop: '1px solid #f0f0f0', paddingTop: 12, marginTop: 4, marginBottom: 8 }}>
            <strong>产品参数</strong>
            <Space wrap>
              <Button size="small" disabled={!selectedCategoryID || availableAttributes.length === 0} onClick={() => add({ sort_order: fields.length })}>选择已有值</Button>
              <Button size="small" disabled={!selectedCategoryID} onClick={() => openParameter('value')}>为已有参数新增值</Button>
              <Button size="small" type="primary" ghost disabled={!selectedCategoryID} onClick={() => openParameter('attribute')}>新建参数和值</Button>
            </Space>
          </div>
          {fields.map((field, index) => <div key={field.key} className="catalog-inline-row">
            <strong>参数 {index + 1}</strong>
            <Form.Item name={[field.name, 'attribute_id']} rules={[{ required: true, message: '请选择参数' }]}><Select showSearch optionFilterProp="label" placeholder="参数" options={availableAttributes.map(attribute => ({ value: attribute.id, label: `${translated(attribute.translations, activeLanguage)}${attribute.category_id == null ? ' · 全局' : ''}` }))} onChange={() => form.setFieldValue(['attribute_values', field.name, 'value_id'], undefined)} /></Form.Item>
            <Form.Item noStyle shouldUpdate>{() => {
              const attributeID = form.getFieldValue(['attribute_values', field.name, 'attribute_id'])
              const attribute = attrs.find(item => item.id === attributeID)
              return <Form.Item name={[field.name, 'value_id']} rules={[{ required: true, message: '请选择值' }]}><Select showSearch optionFilterProp="label" placeholder="值" options={attribute?.values.map(value => ({ value: value.id, label: translated(value.translations, activeLanguage, 'label') })) ?? []} /></Form.Item>
            }}</Form.Item>
            <Space size="small"><Button size="small" disabled={index === 0} onClick={() => move(index, index - 1)}>↑</Button><Button size="small" disabled={index === fields.length - 1} onClick={() => move(index, index + 1)}>↓</Button><Button size="small" danger onClick={() => remove(field.name)}>移除</Button></Space>
          </div>)}
        </>}</Form.List>
      </Card>
      <Tabs activeKey={activeLanguage} onChange={setActiveLanguage} items={languages.map(language => ({ key: language.code, label: languageLabel(language) }))} style={{ marginTop: 12 }} />
      {languages.map((language, languageIndex) => <div key={language.code} style={{ display: activeLanguage === language.code ? 'block' : 'none' }}>
        <Card title={`多语言内容 · ${languageLabel(language)}`} size="small">
          <Form.Item name={['translations', languageIndex, 'locale']} hidden><Input /></Form.Item>
          <Row gutter={16}>
            <Col xs={24} lg={12}>
              <Form.Item name={['translations', languageIndex, 'name']} label="商品名称" rules={language.code === 'en' ? [{ required: true, message: '请输入英文商品名称' }] : []}><Input /></Form.Item>
              <Form.Item name={['translations', languageIndex, 'summary']} label="摘要"><Input.TextArea rows={2} /></Form.Item>
            </Col>
            <Col xs={24} lg={12}>
              <Form.Item name={['translations', languageIndex, 'meta_title']} label="SEO 标题"><Input /></Form.Item>
              <Form.Item name={['translations', languageIndex, 'meta_description']} label="SEO 描述"><Input.TextArea rows={3} /></Form.Item>
              {images.map((_, imageIndex) => <div key={imageIndex}>
                <Form.Item name={['images', imageIndex, 'translations', languageIndex, 'locale']} hidden><Input /></Form.Item>
                <Form.Item name={['images', imageIndex, 'translations', languageIndex, 'alt']} label={`图片 ${imageIndex + 1} · Alt 文本`}><Input /></Form.Item>
              </div>)}
            </Col>
          </Row>
          <Form.Item name={['translations', languageIndex, 'description']} label="详细描述"><RichTextEditor minHeight={280} /></Form.Item>
        </Card>
      </div>)}
    </Form>}
    <Modal title={parameterMode === 'attribute' ? '新建参数和值' : '为已有参数新增值'} open={parameterMode !== null} onCancel={() => setParameterMode(null)} onOk={saveParameter} okButtonProps={{ loading: savingParameter }} destroyOnHidden>
      <Form form={parameterForm} layout="vertical">
        {parameterMode === 'attribute' ? <>
          <Form.Item name="name" label="英文参数名称" rules={[{ required: true, whitespace: true, message: '请输入英文参数名称' }]}><Input placeholder="例如 Material" /></Form.Item>
          <Form.Item name="code" label="参数代码" rules={[{ required: true, whitespace: true, message: '请输入参数代码' }]}><Input placeholder="material" /></Form.Item>
        </> : <Form.Item name="attribute_id" label="已有参数" rules={[{ required: true, message: '请选择参数' }]}><Select showSearch optionFilterProp="label" options={availableAttributes.filter(attribute => attribute.status === 'active').map(attribute => ({ value: attribute.id, label: translated(attribute.translations, 'en') }))} /></Form.Item>}
        <Form.List name="values" rules={[{ validator: async (_, values) => { if (!values?.length) throw new Error('请至少添加一个参数值') } }]}>{(fields, { add, remove }, { errors }) => <>
          {fields.map((field, index) => <Row key={field.key} gutter={8} align="middle">
            <Col xs={24} sm={11}><Form.Item name={[field.name, 'label']} label={`英文值 ${index + 1}`} rules={[{ required: true, whitespace: true, message: '请输入英文参数值' }]}><Input placeholder="例如 Cotton" /></Form.Item></Col>
            <Col xs={20} sm={10}><Form.Item name={[field.name, 'code']} label="值代码" rules={[{ required: true, whitespace: true, message: '请输入值代码' }]}><Input placeholder="cotton" /></Form.Item></Col>
            <Col xs={4} sm={3}>{parameterMode === 'attribute' && <Button size="small" danger disabled={fields.length === 1} onClick={() => remove(field.name)}>删除</Button>}</Col>
          </Row>)}
          <Form.ErrorList errors={errors} />
          {parameterMode === 'attribute' && <Button size="small" onClick={() => add({ label: '', code: '' })}>再添加一个值</Button>}
        </>}</Form.List>
      </Form>
    </Modal>
  </Space>
}
