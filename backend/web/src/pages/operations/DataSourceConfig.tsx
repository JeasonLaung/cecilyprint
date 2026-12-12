import { useEffect, useMemo, useState, type Key } from 'react'
import { InfoCircleOutlined, ReloadOutlined } from '@ant-design/icons'
import { Alert, Button, Card, Checkbox, Divider, Form, Input, Modal, Popover, Space, Spin, Tabs, Tag, Tree, Typography, message } from 'antd'
import type { TreeDataNode } from 'antd'
import { getSitemapPages, listSettings, submitIndexNow, testGoogleConnection, upsertSetting, type IndexNowSubmitResult, type SEOSetting, type SitemapPage } from '../../api/seo'

interface Props { open: boolean; onClose: () => void; onSaved?: () => void }
type Values = Record<string, string | boolean>

const fields = [
  ['ga_measurement_id', 'ga4.measurement_id'],
  ['ga_property_id', 'ga4.property_id'],
  ['ga_enabled', 'analytics.enabled'],
  ['ga_client_id', 'ga4.oauth.client_id'],
  ['ga_client_secret', 'ga4.oauth.client_secret'],
  ['ga_refresh_token', 'ga4.oauth.refresh_token'],
  ['gsc_resource', 'gsc.resource'],
  ['gsc_sitemap_url', 'gsc.sitemap_url'],
  ['gsc_enabled', 'seo.google_search_console.enabled'],
  ['gsc_client_id', 'gsc.oauth.client_id'],
  ['gsc_client_secret', 'gsc.oauth.client_secret'],
  ['gsc_refresh_token', 'gsc.oauth.refresh_token'],
  ['indexnow_enabled', 'seo.indexnow_enabled'],
  ['indexnow_key', 'seo.indexnow_key'],
  ['indexnow_auto_submit', 'seo.indexnow_auto_submit'],
  ['bing_enabled', 'bing.verification_enabled'],
  ['bing_site_auth_xml', 'bing.site_auth_xml'],
] as const

const secretFields = new Set(['ga_client_secret', 'ga_refresh_token', 'gsc_client_secret', 'gsc_refresh_token'])

function sitemapLocale(path: string) {
  const locale = path.split('/').filter(Boolean)[0]
  return locale && /^[a-z]{2}$/i.test(locale) ? locale.toLowerCase() : 'other'
}

function buildSitemapTree(pages: SitemapPage[]): TreeDataNode[] {
  const sitemapGroups = new Map<string, Map<string, SitemapPage[]>>()
  for (const page of pages) {
    const sitemap = page.sitemap || 'sitemap.xml'
    const locale = sitemapLocale(page.path)
    const localeGroups = sitemapGroups.get(sitemap) || new Map<string, SitemapPage[]>()
    const localePages = localeGroups.get(locale) || []
    localePages.push(page)
    localeGroups.set(locale, localePages)
    sitemapGroups.set(sitemap, localeGroups)
  }
  return [...sitemapGroups.entries()].sort(([left], [right]) => left.localeCompare(right)).map(([sitemap, localeGroups]) => ({
    key: `sitemap:${sitemap}`,
    title: `${sitemap}（${[...localeGroups.values()].reduce((total, list) => total + list.length, 0)}）`,
    children: [...localeGroups.entries()].sort(([left], [right]) => left.localeCompare(right)).map(([locale, localePages]) => ({
      key: `sitemap:${sitemap}:locale:${locale}`,
      title: `${locale === 'other' ? '其他页面' : locale.toUpperCase()}（${localePages.length}）`,
      children: localePages.sort((left, right) => left.path.localeCompare(right.path)).map((page) => ({
        key: `url:${page.url}`,
        title: page.url,
      })),
    })),
  }))
}

export default function DataSourceConfig({ open, onClose, onSaved }: Props) {
  const [form] = Form.useForm<Values>()
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState<'ga4' | 'gsc' | null>(null)
  const [submittingIndexNow, setSubmittingIndexNow] = useState(false)
  const [indexNowResult, setIndexNowResult] = useState<{ success: boolean; message: string } | null>(null)
  const [indexNowResponse, setIndexNowResponse] = useState<IndexNowSubmitResult | null>(null)
  const [rows, setRows] = useState<SEOSetting[]>([])
  const [sitemapPages, setSitemapPages] = useState<SitemapPage[]>([])
  const [selectedSitemapKeys, setSelectedSitemapKeys] = useState<Key[]>([])
  const [loadingSitemap, setLoadingSitemap] = useState(false)
  const [lastIndexNowSubmittedAt, setLastIndexNowSubmittedAt] = useState('')

  const sitemapTree = useMemo(() => buildSitemapTree(sitemapPages), [sitemapPages])
  const sitemapURLByKey = useMemo(() => new Map(sitemapPages.map((page) => [`url:${page.url}`, page.url])), [sitemapPages])

  async function loadSitemap() {
    setLoadingSitemap(true)
    try {
      const pages = await getSitemapPages()
      setSitemapPages(pages)
    } catch (e) {
      setSitemapPages([])
      setSelectedSitemapKeys([])
      message.error(`读取 Sitemap 失败：${(e as Error).message}`)
    } finally {
      setLoadingSitemap(false)
    }
  }

  useEffect(() => {
    if (!open) return
    void loadSitemap()
    setLoading(true)
    listSettings().then((items) => {
      setIndexNowResult(null)
      setRows(items)
      setLastIndexNowSubmittedAt(items.find((item) => item.key === 'seo.indexnow_last_submitted_at')?.value || '')
      const values: Values = {}
      for (const [name, key] of fields) {
        const row = items.find((item) => item.key === key)
        if (name.endsWith('_enabled') || name === 'ga_enabled' || name === 'indexnow_auto_submit') values[name] = row?.value === 'true'
        else values[name] = row?.value === '********' ? '' : (row?.value || '')
        if (secretFields.has(name)) values[`${name}_clear`] = false
      }
      form.resetFields()
      form.setFieldsValue(values)
    }).catch((e) => message.error((e as Error).message)).finally(() => setLoading(false))
  }, [open, form])

  useEffect(() => {
    const lastSubmitted = Date.parse(lastIndexNowSubmittedAt)
    setSelectedSitemapKeys(sitemapPages.filter((page) => {
      if (!Number.isFinite(lastSubmitted) || !page.lastmod) return true
      const lastModified = Date.parse(page.lastmod)
      return !Number.isFinite(lastModified) || lastModified > lastSubmitted
    }).map((page) => `url:${page.url}`))
  }, [sitemapPages, lastIndexNowSubmittedAt])

  async function save() {
    const values = await form.validateFields()
    const touchedFields = fields.filter(([name]) => form.isFieldTouched(name) || Boolean(values[`${name}_clear`]))
    if (!touchedFields.length) {
      message.info('没有需要保存的更改')
      return
    }
    const touched = (name: string) => touchedFields.some(([field]) => field === name)
    const measurementID = String(values.ga_measurement_id || '').trim().toUpperCase()
    if ((touched('ga_enabled') || touched('ga_measurement_id')) && values.ga_enabled && !/^G-[A-Z0-9]{4,20}$/.test(measurementID)) {
      message.error('启用 GA4 前，请填写有效的 Measurement ID（例如 G-XXXXXXXXXX）')
      return
    }
    values.ga_measurement_id = measurementID
    const indexNowKey = String(values.indexnow_key || '').trim()
    if ((touched('indexnow_enabled') || touched('indexnow_key')) && values.indexnow_enabled && !/^[A-Za-z0-9-]{8,128}$/.test(indexNowKey)) {
      message.error('启用 IndexNow 前，请填写 8–128 位字母、数字或连字符组成的 Key')
      return
    }
    values.indexnow_key = indexNowKey
    const bingXML = String(values.bing_site_auth_xml || '').trim().replace(/^\uFEFF/, '').trim()
    if ((touched('bing_enabled') || touched('bing_site_auth_xml')) && values.bing_enabled && (!bingXML.startsWith('<?xml') || !/<users(?:\s[^>]*)?>[\s\S]*<user(?:\s[^>]*)?>[^<]+<\/user>[\s\S]*<\/users>/.test(bingXML))) {
      message.error('启用 Bing 验证前，请粘贴 Bing Webmaster Tools 下载的完整 BingSiteAuth.xml 内容')
      return
    }
    values.bing_site_auth_xml = bingXML
    setSaving(true)
    try {
      await Promise.all(touchedFields.map(([name, key]) => {
        const value = String(values[name] ?? '')
        const secret = key.includes('client_secret') || key.includes('refresh_token')
        const group = key.startsWith('ga4') || key.startsWith('analytics') ? 'ga4' : key.startsWith('gsc') || key.startsWith('seo.google') ? 'gsc' : key.startsWith('index') || key.includes('indexnow') ? 'indexnow' : key.startsWith('bing') ? 'bing' : 'site'
        return upsertSetting(key, { value, is_secret: secret, clear_secret: secret && Boolean(values[`${name}_clear`]), group })
      }))
      message.success('数据源配置已保存到 admin_settings')
      onSaved?.()
      onClose()
    } catch (e) { message.error((e as Error).message) } finally { setSaving(false) }
  }

  async function testConnection(provider: 'ga4' | 'gsc') {
    setTesting(provider)
    try {
      const result = await testGoogleConnection(provider)
      message.success(`${provider === 'ga4' ? 'GA4' : 'Search Console'} OAuth 连接成功，Token 有效期 ${result.expires_in} 秒`)
    } catch (e) {
      message.error((e as Error).message)
    } finally {
      setTesting(null)
    }
  }

  async function pushIndexNow() {
    const selectedURLs = selectedSitemapKeys.map((key) => sitemapURLByKey.get(String(key))).filter((url): url is string => Boolean(url))
    if (!selectedURLs.length) {
      message.warning('请从 Sitemap 选择至少一个 URL')
      return
    }
    setSubmittingIndexNow(true)
    setIndexNowResult(null)
    setIndexNowResponse(null)
    try {
      const result = await submitIndexNow(selectedURLs)
      setIndexNowResponse(result)
      if (result.success && result.submitted_at) setLastIndexNowSubmittedAt(result.submitted_at)
      const text = result.success
        ? `推送成功：已提交 ${result.submitted_count} 个 URL（IndexNow HTTP ${result.http_status}）`
        : `推送失败：${result.error || `IndexNow HTTP ${result.http_status}`}`
      setIndexNowResult({ success: result.success, message: text })
      if (result.success) message.success(text)
      else message.error(text)
    } catch (e) {
      const text = (e as Error).message || 'IndexNow 推送失败'
      setIndexNowResult({ success: false, message: text })
      message.error(text)
    } finally {
      setSubmittingIndexNow(false)
    }
  }

  const secretValue = (name: string) => rows.find((item) => item.key === fields.find(([field]) => field === name)?.[1])?.value === '********'
  const input = (name: string, label: string, placeholder?: string) => <div><Form.Item name={name} label={label}><Input.Password placeholder={secretValue(name) ? '已保存；留空保持不变' : placeholder} /></Form.Item>{secretValue(name) && <Form.Item name={`${name}_clear`} valuePropName="checked"><Checkbox>清除已保存的 {label}</Checkbox></Form.Item>}</div>
  const textInput = (name: string, label: string, placeholder?: string) => <Form.Item name={name} label={label}><Input placeholder={placeholder} /></Form.Item>
  const check = (name: string, label: string) => <Form.Item name={name} valuePropName="checked" noStyle><Checkbox>{label}</Checkbox></Form.Item>
  const gscOAuthHelp = <div style={{ maxWidth: 420, lineHeight: 1.6 }}>
    <Typography.Text strong>获取 Search Console Refresh Token</Typography.Text>
    <ol style={{ margin: '8px 0 0', paddingLeft: 20 }}>
      <li>在 Google Cloud 项目中启用 Search Console API，并创建 Web application 类型的 OAuth Client。</li>
      <li>将回调地址 <Typography.Text code>https://developers.google.com/oauthplayground</Typography.Text> 加入 Authorized redirect URIs。</li>
      <li>打开 <a href="https://developers.google.com/oauthplayground" target="_blank" rel="noreferrer">Google OAuth 2.0 Playground</a>，点击右上角设置，勾选 Use your own OAuth credentials，填写同一组 Client ID 和 Client Secret。</li>
      <li>在 Step 1 输入 <Typography.Text code>https://www.googleapis.com/auth/webmasters</Typography.Text>，授权有权访问该 Search Console 资源的 Google 账号。</li>
      <li>点击 Exchange authorization code for tokens，在 Step 2 复制 Refresh token。</li>
      <li>将 Client ID、Client Secret 和 Refresh Token 填入本页 Search Console 配置后保存。</li>
    </ol>
    <Typography.Text type="secondary">如果没有返回 Refresh Token，请先撤销该 OAuth 应用的授权，再重新授权；Refresh Token 属于敏感凭据，请勿公开。</Typography.Text>
  </div>

  const tabs = [
    { key: 'ga4', label: 'Google Analytics 4', children: <section className="datasource-section"><div className="form-two-col">{textInput('ga_measurement_id', 'Measurement ID', 'G-XXXXXXXXXX')}{textInput('ga_property_id', 'Property ID', '123456789')}</div><div className="datasource-check">{check('ga_enabled', '启用')}</div><Divider orientation="left">GA4 OAuth 授权信息</Divider><div className="form-two-col">{textInput('ga_client_id', 'Client ID')}{input('ga_client_secret', 'Client Secret')}{input('ga_refresh_token', 'Refresh Token')}</div><Typography.Text type="secondary">仅授权 analytics.readonly 权限；敏感字段在后台接口中脱敏显示。</Typography.Text><div><Button loading={testing === 'ga4'} disabled={saving} onClick={() => testConnection('ga4')}>测试 OAuth 连接</Button></div></section> },
    { key: 'gsc', label: 'Google Search Console', children: <section className="datasource-section">{textInput('gsc_resource', '资源地址', 'sc-domain:example.com')}{textInput('gsc_sitemap_url', 'Sitemap 地址', 'https://example.com/sitemap.xml')}<div className="datasource-check">{check('gsc_enabled', '启用')}</div><Divider orientation="left">Search Console OAuth 授权信息 <Popover content={gscOAuthHelp} title={null} trigger="click" placement="rightTop"><InfoCircleOutlined style={{ color: '#1677ff', cursor: 'pointer' }} /></Popover></Divider><div className="form-two-col">{textInput('gsc_client_id', 'Client ID')}{input('gsc_client_secret', 'Client Secret')}{input('gsc_refresh_token', 'Refresh Token')}</div><Typography.Text type="secondary">仅授权 webmasters 权限，用于提交和读取 Sitemap 数据。</Typography.Text><div><Button loading={testing === 'gsc'} disabled={saving} onClick={() => testConnection('gsc')}>测试 OAuth 连接</Button></div></section> },
    { key: 'indexnow', label: 'IndexNow', children: <section className="datasource-section"><div className="datasource-check">{check('indexnow_enabled', '启用')}</div>{textInput('indexnow_key', 'IndexNow Key')}<div className="datasource-check">{check('indexnow_auto_submit', '发布后自动提交')}</div><Typography.Text type="secondary">前台发布时会在网站根目录生成 /{'{Key}'}.txt，并仅提交上次成功推送后有更新的 Sitemap URL。</Typography.Text><Divider orientation="left">手动推送</Divider><Typography.Paragraph type="secondary">从 Sitemap 树勾选本次需要提交的完整 URL。系统会根据 lastmod 自动取消未更新页面的勾选；缺少 lastmod 的页面继续保留，避免漏推。</Typography.Paragraph><Typography.Paragraph><Typography.Text strong>上次成功推送：</Typography.Text><Typography.Text>{lastIndexNowSubmittedAt ? new Date(lastIndexNowSubmittedAt).toLocaleString() : '暂无记录'}</Typography.Text></Typography.Paragraph><Card className="indexnow-sitemap-card" size="small" title={`Sitemap 页面（${sitemapPages.length}）`} extra={<Button type="text" size="small" icon={<ReloadOutlined />} loading={loadingSitemap} onClick={() => void loadSitemap()}>刷新</Button>}><Spin spinning={loadingSitemap}><div className="indexnow-sitemap-tree">{sitemapTree.length ? <Tree checkable defaultExpandAll treeData={sitemapTree} checkedKeys={selectedSitemapKeys} onCheck={(keys) => setSelectedSitemapKeys(keys as Key[])} /> : <Typography.Text type="secondary">暂无可选页面</Typography.Text>}</div></Spin></Card><Space wrap><Button type="primary" loading={submittingIndexNow} disabled={saving || loading || loadingSitemap} onClick={pushIndexNow}>推送选中的 URL</Button><Typography.Text type="secondary">已选择 {selectedSitemapKeys.filter((key) => sitemapURLByKey.has(String(key))).length} 个更新页面</Typography.Text></Space>{indexNowResult && <Alert showIcon type={indexNowResult.success ? 'success' : 'error'} message={indexNowResult.success ? 'IndexNow 推送成功' : 'IndexNow 推送失败'} description={indexNowResult.message} />}{indexNowResponse && <Card className="indexnow-response" size="small" title="IndexNow 接口响应" extra={<Tag color={indexNowResponse.success ? 'success' : 'error'}>HTTP {indexNowResponse.http_status}</Tag>}><Typography.Text strong>Response Headers</Typography.Text><pre>{Object.entries(indexNowResponse.response_headers || {}).sort(([left], [right]) => left.localeCompare(right)).map(([name, values]) => `${name}: ${values.join(', ')}`).join('\n') || '（无响应头）'}</pre><Typography.Text strong>Response Body</Typography.Text><pre>{indexNowResponse.response_body || '（空响应正文）'}</pre></Card>}</section> },
    { key: 'bing', label: 'Bing Webmaster Tools', children: <section className="datasource-section"><div className="datasource-check">{check('bing_enabled', '生成 BingSiteAuth.xml')}</div><Form.Item name="bing_site_auth_xml" label="BingSiteAuth.xml 内容"><Input.TextArea rows={6} placeholder={'<?xml version="1.0"?>\n<users>...</users>'} /></Form.Item><Typography.Text type="secondary">从 Bing Webmaster Tools 下载 BingSiteAuth.xml，用文本编辑器打开并粘贴完整内容；下一次前台构建时写入网站根目录。</Typography.Text></section> },
  ]

  return <Modal open={open} width={900} centered destroyOnClose styles={{ body: { maxHeight: '76vh', overflowY: 'auto' } }} onCancel={onClose} footer={<><Button onClick={onClose}>取消</Button><Button type="primary" loading={saving} onClick={save}>保存配置</Button></>} title={<div><Typography.Title level={4} style={{ margin: 0 }}>配置搜索数据源</Typography.Title><Typography.Text type="secondary">保存连接配置，并管理搜索引擎验证与 URL 提交。</Typography.Text></div>}>
    <Spin spinning={loading}><Form form={form} layout="vertical" className="datasource-form">
      <Tabs defaultActiveKey="ga4" items={tabs} />
    </Form></Spin>
  </Modal>
}
