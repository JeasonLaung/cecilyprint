import { ArrowLeftOutlined, SaveOutlined } from '@ant-design/icons'
import { Button, Card, Col, Form, Input, InputNumber, Row, Select, Space, Spin, Tabs, Typography, message } from 'antd'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { createContent, getContent, updateContent, type ContentEntry, type ContentType } from '../../api/content'
import { getI18nSettings, type I18nLanguage } from '../../api/system'
import FilePicker from '../../components/FilePicker'
import RichTextEditor from '../../components/RichTextEditor'
import './ContentEditor.css'

const fallbackLanguage: I18nLanguage = {
  code: 'en', name: 'English', native_name: 'English', enabled: true, is_default: true, sort_order: 10,
}

const slugify = (value: string) => value.trim().toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/(^-|-$)/g, '')

const emptyContent = (type: ContentType, locale: string, slug = ''): Partial<ContentEntry> => ({
  type, locale, slug, status: 'draft', sort_order: 0,
  title: '', excerpt: '', body: '<p><br></p>', cover_image: '', icon: type === 'knowledge' ? '📋' : '',
  author: '', seo_title: '', seo_description: '',
})

export default function ContentEditor({ type }: { type: ContentType }) {
  const { id } = useParams()
  const editingID = id ? Number(id) : 0
  const nav = useNavigate()
  const [form] = Form.useForm<Partial<ContentEntry>>()
  const [languages, setLanguages] = useState<I18nLanguage[]>([fallbackLanguage])
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [activeLocale, setActiveLocale] = useState('en')
  const drafts = useRef<Record<string, Partial<ContentEntry>>>({})
  const sharedSlug = useRef('')
  const basePath = `/content/${type}`

  const enabledLanguages = useMemo(() => {
    const active = languages.filter((language) => language.enabled)
    return (active.length ? active : [fallbackLanguage]).sort((a, b) => a.sort_order - b.sort_order)
  }, [languages])

  useEffect(() => {
    let active = true
    Promise.all([
      getI18nSettings().catch(() => ({ languages: [fallbackLanguage] })),
      editingID ? getContent(editingID) : Promise.resolve(null),
    ]).then(([settings, content]) => {
      if (!active) return
      const configuredLanguages = settings.languages.length ? settings.languages : [fallbackLanguage]
      setLanguages(configuredLanguages)
      if (content) {
        if (content.type !== type) throw new Error('内容类型与当前页面不匹配')
        form.setFieldsValue(content)
      } else {
        const defaultLanguage = configuredLanguages.find((item) => item.is_default && item.enabled)
          || configuredLanguages.find((item) => item.enabled)
          || fallbackLanguage
        const initialValues = emptyContent(type, defaultLanguage.code)
        setActiveLocale(defaultLanguage.code)
        drafts.current[defaultLanguage.code] = initialValues
        form.setFieldsValue(initialValues)
      }
    }).catch((error) => {
      message.error((error as Error).message)
      nav(basePath, { replace: true })
    }).finally(() => active && setLoading(false))
    return () => { active = false }
  }, [basePath, editingID, form, nav, type])

  useEffect(() => {
    if (editingID || loading) return
    form.resetFields()
    form.setFieldsValue(drafts.current[activeLocale] || emptyContent(type, activeLocale, sharedSlug.current))
  }, [activeLocale, editingID, form, loading, type])

  const currentLocale = Form.useWatch('locale', form)
  const languageOptions = languages.filter((item) => item.enabled || item.code === currentLocale).map((item) => ({
    label: `${item.native_name} (${item.code})${item.enabled ? '' : ' · 已关闭'}`, value: item.code, disabled: !item.enabled,
  }))

  async function save() {
    const values = await form.validateFields()
    setSaving(true)
    try {
      if (editingID) {
        await updateContent(editingID, { ...values, type })
      } else {
        drafts.current[activeLocale] = { ...values, type, locale: activeLocale }
        const translations = enabledLanguages
          .map((language) => drafts.current[language.code])
          .filter((draft): draft is Partial<ContentEntry> => Boolean(draft?.title?.trim()))
        const slug = sharedSlug.current || values.slug || ''
        const incomplete = translations.find((draft) => !draft.body)
        if (!slug) throw new Error('请输入 URL Slug')
        if (incomplete) throw new Error(`请完善 ${incomplete.locale} 语言的正文`)
        await Promise.all(translations.map((draft) => createContent({ ...draft, type, slug })))
      }
      message.success('内容已保存；发布内容将在下次前端构建时生效')
      nav(basePath)
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setSaving(false)
    }
  }

  if (loading) return <Spin size="large" style={{ display: 'block', margin: '80px auto' }} />

  const editorForm = renderEditorForm()

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    <div className="content-editor-header">
      <Space>
        <Button icon={<ArrowLeftOutlined />} onClick={() => nav(basePath)}>返回</Button>
        <div>
          <Typography.Title level={4} style={{ margin: 0 }}>{editingID ? '编辑' : '新建'}{type === 'blog' ? '博客' : ' Knowledge'}</Typography.Title>
          <Typography.Text type="secondary">{editingID ? '修改正文与发布信息' : '创建一篇新的多语言内容'}</Typography.Text>
        </div>
      </Space>
      <div className="content-editor-actions">
        <Button onClick={() => nav(basePath)}>取消</Button>
        <Button type="primary" icon={<SaveOutlined />} loading={saving} onClick={save}>保存内容</Button>
      </div>
    </div>
    {editingID ? editorForm : <Tabs
      className="content-language-tabs"
      tabPosition="left"
      activeKey={activeLocale}
      onChange={setActiveLocale}
      items={enabledLanguages.map((language) => ({
        key: language.code,
        label: <span>{language.native_name} <Typography.Text type="secondary">({language.code})</Typography.Text></span>,
        children: editorForm,
      }))}
    />}
  </Space>

  function renderEditorForm() {
    return <Form form={form} layout="vertical" autoComplete="off" onValuesChange={(changed, values) => {
      if (!editingID) {
        if (typeof changed.title === 'string' && !form.getFieldValue('slug')) {
          const generatedSlug = slugify(changed.title)
          form.setFieldValue('slug', generatedSlug)
          values.slug = generatedSlug
        }
        if (typeof values.slug === 'string') sharedSlug.current = values.slug
        drafts.current[activeLocale] = { ...values, type, locale: activeLocale }
      }
    }}>
      <Row gutter={[16, 16]}>
        <Col xs={24} xl={17}>
          <Space direction="vertical" size="middle" style={{ width: '100%' }}>
            <Card title="内容">
              <Row gutter={16}>
                <Col xs={24} md={editingID ? 16 : 24}><Form.Item name="title" label="标题" rules={[{ required: true, message: '请输入标题' }]}><Input size="large" placeholder="请输入内容标题" /></Form.Item></Col>
                {Boolean(editingID) && <Col xs={24} md={8}><Form.Item name="locale" label="语言" rules={[{ required: true }]}><Select options={languageOptions} /></Form.Item></Col>}
              </Row>
              <Form.Item name="excerpt" label={type === 'blog' ? '摘要' : '卡片描述'}><Input.TextArea rows={3} showCount maxLength={500} /></Form.Item>
              <Form.Item name="body" label="正文" rules={[{ required: true, message: '请输入正文' }]}><RichTextEditor minHeight={440} /></Form.Item>
            </Card>
            <Card title="搜索引擎信息">
              <Form.Item name="seo_title" label="SEO 标题"><Input showCount maxLength={255} /></Form.Item>
              <Form.Item name="seo_description" label="SEO 描述"><Input.TextArea rows={3} showCount maxLength={500} /></Form.Item>
            </Card>
          </Space>
        </Col>
        <Col xs={24} xl={7}>
          <Space direction="vertical" size="middle" style={{ width: '100%' }}>
            <Card title="发布设置">
              <Form.Item name="status" label="状态"><Select options={[
                { label: '草稿', value: 'draft' }, { label: '发布', value: 'published' }, { label: '停用', value: 'disabled' },
              ]} /></Form.Item>
              <Form.Item name="slug" label="URL Slug" rules={[{ required: true }, { pattern: /^[a-z0-9]+(?:-[a-z0-9]+)*$/, message: '仅小写字母、数字和连字符' }]}><Input placeholder="wholesale-buying-guide" /></Form.Item>
              <Form.Item name="sort_order" label="排序"><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
              <Typography.Text type="secondary">发布状态的内容会在下次前端构建后对外展示。</Typography.Text>
            </Card>
            <Card title="展示信息">
              <Form.Item name="cover_image" label="封面图"><FilePicker accept="image/*" maxSize={10} /></Form.Item>
              {type === 'knowledge' && <Form.Item name="icon" label="Knowledge 图标"><Input placeholder="📋" /></Form.Item>}
              <Form.Item name="author" label="作者"><Input /></Form.Item>
            </Card>
          </Space>
        </Col>
      </Row>
    </Form>
  }
}
