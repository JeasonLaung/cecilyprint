import { DeleteOutlined, SaveOutlined } from '@ant-design/icons'
import { Alert, Button, Card, Form, Input, Popconfirm, Space, Spin, Tabs, Tag, Typography, message } from 'antd'
import { useEffect, useMemo, useRef, useState } from 'react'
import {
  createContent,
  deleteContent,
  listContent,
  updateContent,
  type ContentEntry,
} from '../../api/content'
import { getI18nSettings, type I18nLanguage } from '../../api/system'
import RichTextEditor from '../../components/RichTextEditor'
import './LegalPages.css'

type LegalSlug = 'terms-and-conditions' | 'privacy-policy' | 'refund-and-returns-policy' | 'copyright-notice'
type LegalFormValues = Pick<ContentEntry, 'title' | 'body' | 'seo_title' | 'seo_description'>

const fallbackLanguage: I18nLanguage = {
  code: 'en', name: 'English', native_name: 'English', enabled: true, is_default: true, sort_order: 10,
}

const legalPages: Array<{ slug: LegalSlug; title: string; description: string; sortOrder: number }> = [
  {
    slug: 'terms-and-conditions',
    title: 'Terms and Conditions',
    description: 'Website use, information, intellectual property and external links.',
    sortOrder: 10,
  },
  {
    slug: 'privacy-policy',
    title: 'Privacy Policy',
    description: 'How personal data is collected, used, stored and protected.',
    sortOrder: 20,
  },
  { slug: 'refund-and-returns-policy', title: 'Refund and Returns Policy', description: 'Returns, refunds, exchanges and return shipping.', sortOrder: 30 },
  { slug: 'copyright-notice', title: 'Copyright Notice', description: 'Copyright ownership, permitted use and reproduction of website content.', sortOrder: 40 },
]

const emptyValues = (page: (typeof legalPages)[number]): LegalFormValues => ({
  title: page.title,
  body: '',
  seo_title: page.title,
  seo_description: page.description,
})

const valuesFromEntry = (entry: ContentEntry): LegalFormValues => ({
  title: entry.title,
  body: entry.body,
  seo_title: entry.seo_title,
  seo_description: entry.seo_description,
})

export default function LegalPages() {
  const [form] = Form.useForm<LegalFormValues>()
  const [languages, setLanguages] = useState<I18nLanguage[]>([fallbackLanguage])
  const [entries, setEntries] = useState<ContentEntry[]>([])
  const [activeLocale, setActiveLocale] = useState('en')
  const [activeSlug, setActiveSlug] = useState<LegalSlug>('terms-and-conditions')
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [dirtyKeys, setDirtyKeys] = useState<Set<string>>(new Set())
  const drafts = useRef<Record<string, LegalFormValues>>({})

  const enabledLanguages = useMemo(() => {
    const active = languages.filter((language) => language.enabled)
    return (active.length ? active : [fallbackLanguage]).sort((a, b) => a.sort_order - b.sort_order)
  }, [languages])

  const page = legalPages.find((item) => item.slug === activeSlug) || legalPages[0]
  const currentEntry = entries.find((entry) => entry.locale === activeLocale && entry.slug === activeSlug) || (activeSlug === 'terms-and-conditions' ? entries.find(entry => entry.locale === activeLocale && entry.slug === 'terms-of-service') : undefined)
  const englishEntry = entries.find((entry) => entry.locale === 'en' && entry.slug === activeSlug) || (activeSlug === 'terms-and-conditions' ? entries.find(entry => entry.locale === 'en' && entry.slug === 'terms-of-service') : undefined)
  const selectionKey = `${activeLocale}:${activeSlug}`

  useEffect(() => {
    let active = true
    Promise.all([
      getI18nSettings().catch(() => ({ languages: [fallbackLanguage] })),
      listContent({ type: 'legal', page: 1, size: 200 }),
    ]).then(([settings, content]) => {
      if (!active) return
      const configuredLanguages = settings.languages.length ? settings.languages : [fallbackLanguage]
      const activeLanguages = configuredLanguages.filter((language) => language.enabled)
      const initialLanguage = activeLanguages.find((language) => language.code === 'en')
        || activeLanguages.find((language) => language.is_default)
        || activeLanguages[0]
        || fallbackLanguage
      setLanguages(configuredLanguages)
      setEntries(content.list)
      setActiveLocale(initialLanguage.code)
    }).catch((error) => message.error((error as Error).message))
      .finally(() => active && setLoading(false))
    return () => { active = false }
  }, [])

  useEffect(() => {
    form.resetFields()
    form.setFieldsValue(drafts.current[selectionKey] || (currentEntry ? valuesFromEntry(currentEntry) : emptyValues(page)))
  }, [activeLocale, activeSlug, currentEntry, form, page, selectionKey])

  function markDraft(_: Partial<LegalFormValues>, values: LegalFormValues) {
    drafts.current[selectionKey] = values
    setDirtyKeys((current) => new Set(current).add(selectionKey))
  }

  async function save() {
    const values = await form.validateFields()
    setSaving(true)
    try {
      const payload = {
        ...values,
        type: 'legal' as const,
        locale: activeLocale,
        slug: activeSlug,
        status: 'published' as const,
        published_at: currentEntry?.published_at || new Date().toISOString(),
        excerpt: '', cover_image: '', icon: '', author: '', sort_order: page.sortOrder,
      }
      const saved = currentEntry
        ? await updateContent(currentEntry.id, payload)
        : await createContent(payload)
      setEntries((current) => [...current.filter((entry) => entry.id !== saved.id), saved])
      drafts.current[selectionKey] = valuesFromEntry(saved)
      setDirtyKeys((current) => {
        const next = new Set(current)
        next.delete(selectionKey)
        return next
      })
      message.success('已保存；前台将在下次构建后生效')
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setSaving(false)
    }
  }

  async function removeTranslation() {
    if (!currentEntry) return
    try {
      await deleteContent(currentEntry.id)
      setEntries((current) => current.filter((entry) => entry.id !== currentEntry.id))
      delete drafts.current[selectionKey]
      setDirtyKeys((current) => {
        const next = new Set(current)
        next.delete(selectionKey)
        return next
      })
      message.success('翻译已删除，前台将在下次构建后取消发布该语言版本')
    } catch (error) {
      message.error((error as Error).message)
    }
  }

  if (loading) return <Spin size="large" style={{ display: 'block', margin: '80px auto' }} />

  const editor = <div className="legal-editor-pane">
    <Tabs
      activeKey={activeSlug}
      onChange={(key) => setActiveSlug(key as LegalSlug)}
      items={legalPages.map((item) => ({
        key: item.slug,
        label: <Space size={6}><code>{item.slug}</code>{dirtyKeys.has(`${activeLocale}:${item.slug}`) && <Tag color="gold">未保存</Tag>}</Space>,
      }))}
    />

    {!currentEntry && activeLocale !== 'en' && englishEntry && <Alert
      showIcon
      type="info"
      message={`尚未填写 ${activeLocale} 内容`}
      description={`前台目前自动显示英文版本“${englishEntry.title}”。填写并保存后将改用当前语言。`}
    />}
    {!currentEntry && activeLocale === 'en' && <Alert
      showIcon
      type="warning"
      message="英文默认内容尚未填写"
      description="请先填写并保存英文基准内容，再添加对应语言的翻译。"
    />}

    <Card
      title={<Space><span>{page.title}</span><Tag color={currentEntry ? 'green' : 'default'}>{currentEntry ? '已配置' : '未配置'}</Tag></Space>}
      extra={<Space>
        {activeLocale !== 'en' && currentEntry && <Popconfirm
          title="删除当前语言内容？"
          description="删除后，下次构建将取消发布当前语言的政策正文。"
          okText="删除"
          cancelText="取消"
          onConfirm={removeTranslation}
        >
          <Button danger icon={<DeleteOutlined />}>删除此翻译</Button>
        </Popconfirm>}
        <Button type="primary" icon={<SaveOutlined />} loading={saving} onClick={save}>保存当前页面</Button>
      </Space>}
    >
      <Form form={form} layout="vertical" autoComplete="off" onValuesChange={markDraft}>
        <Form.Item name="title" label="页面标题" rules={[{ required: true, message: '请输入页面标题' }]}>
          <Input size="large" />
        </Form.Item>
        <Form.Item name="body" label="正文" rules={[{ required: true, message: '请输入正文' }]}>
          <RichTextEditor minHeight={480} />
        </Form.Item>
        <Typography.Title level={5}>搜索引擎信息</Typography.Title>
        <Form.Item name="seo_title" label="SEO 标题"><Input showCount maxLength={255} /></Form.Item>
        <Form.Item name="seo_description" label="SEO 描述"><Input.TextArea rows={3} showCount maxLength={500} /></Form.Item>
      </Form>
    </Card>
  </div>

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    <div>
      <Typography.Title level={4} style={{ margin: 0 }}>法律页面</Typography.Title>
      <Typography.Text type="secondary">仅显示当前启用的语言；请先保存英文内容，再填写各语言的标题、正文和 SEO 信息。</Typography.Text>
    </div>
    <Tabs
      className="legal-language-tabs"
      tabPosition="left"
      activeKey={activeLocale}
      onChange={setActiveLocale}
      items={enabledLanguages.map((language) => ({
        key: language.code,
        label: <span>{language.native_name} <Typography.Text type="secondary">({language.code})</Typography.Text></span>,
        children: editor,
      }))}
    />
  </Space>
}
