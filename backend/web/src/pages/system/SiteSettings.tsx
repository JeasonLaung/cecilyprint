import { DeleteOutlined, FacebookFilled, GlobalOutlined, HolderOutlined, HomeOutlined, LinkedinFilled, PictureOutlined, PlusOutlined, SaveOutlined, TikTokFilled, VideoCameraOutlined, YoutubeFilled } from '@ant-design/icons'
import { Alert, Button, Card, Col, Empty, Form, Image, Input, InputNumber, Row, Select, Space, Switch, Tabs, Typography, message } from 'antd'
import { useEffect, useRef, useState, type DragEvent as ReactDragEvent } from 'react'
import axios from 'axios'
import type { ApiEnvelope } from '../../api/client'
import { getSiteSettings, updateSiteSettings, type SiteSettings, type I18nLanguage } from '../../api/system'
import { enabledCatalogLanguages } from '../../api/catalog'
import { orderedTranslations } from '../product/catalogForm'
import FilePicker from '../../components/FilePicker'
import { publicFileURL } from '../../lib/fileUrl'
import { youtubeEmbedURL } from '../../lib/youtube'
import './SiteSettings.css'

const defaults: SiteSettings = {
  homepage_metrics: [],
  site_name: '',
  public_url: '',
  wholesale_moq: 20,
  currency: 'USD',
  gallery_images: [],
  gallery_videos: [],
  gallery_images_enabled: false,
  gallery_videos_enabled: false,
  social_links: { tiktok: '', facebook: '', youtube: '', linkedin: '' },
}

function errorMessage(error: unknown) {
  if (axios.isAxiosError<ApiEnvelope>(error)) return error.response?.data?.message || error.message
  return error instanceof Error ? error.message : '操作失败'
}

function videoSource(value?: string) {
  const input = value?.trim() || ''
  if (!input) return { src: '', embedded: false }
  const iframeSource = input.match(/<iframe[^>]+\bsrc\s*=\s*["']([^"']+)["']/i)?.[1]
  const source = publicFileURL(iframeSource || input)
  try {
    const url = new URL(source, window.location.origin)
    const youtube = youtubeEmbedURL(url.href)
    if (youtube) return { src: youtube, embedded: true }
    const file = /\.(mp4|webm|ogg|ogv|mov|m4v)(?:[?#]|$)/i.test(url.href) || url.pathname.startsWith('/static/files/')
    return { src: url.href, embedded: Boolean(iframeSource || !file) }
  } catch {
    return { src: '', embedded: false }
  }
}

export default function SiteSettingsPage() {
  const [form] = Form.useForm<SiteSettings>()
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [languages, setLanguages] = useState<I18nLanguage[]>([])
  const draggedItem = useRef<{ kind: 'image' | 'video'; index: number } | null>(null)
  const [dragTarget, setDragTarget] = useState<{ kind: 'image' | 'video'; index: number } | null>(null)

  function startDragging(event: ReactDragEvent, kind: 'image' | 'video', index: number) {
    draggedItem.current = { kind, index }
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', `${kind}:${index}`)
  }

  function finishDragging() {
    draggedItem.current = null
    setDragTarget(null)
  }

  function dropItem(event: ReactDragEvent, kind: 'image' | 'video', index: number, move: (from: number, to: number) => void) {
    event.preventDefault()
    const dragged = draggedItem.current
    if (dragged?.kind === kind && dragged.index !== index) move(dragged.index, index)
    finishDragging()
  }

  useEffect(() => {
    Promise.all([getSiteSettings(), enabledCatalogLanguages()])
      .then(([settings, enabledLanguages]) => {
        setLanguages(enabledLanguages)
        form.setFieldsValue({ ...defaults, ...settings, homepage_metrics: (settings.homepage_metrics || []).map(metric => ({
          ...metric, translations: orderedTranslations(metric.translations, enabledLanguages, locale => ({ locale, value: '', label: '' })),
        })) })
      })
      .catch((error) => message.error(errorMessage(error)))
      .finally(() => setLoading(false))
  }, [form])

  async function save() {
    await form.validateFields()
    const values = form.getFieldsValue(true) as SiteSettings
    setSaving(true)
    try {
      const result = await updateSiteSettings(values)
      form.setFieldsValue(result)
      message.success('主站信息已保存；重新构建主站后展示最新数据和 Gallery')
    } catch (error) {
      message.error(errorMessage(error))
    } finally {
      setSaving(false)
    }
  }

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    <div className="content-editor-header">
      <div>
        <Space><HomeOutlined style={{ color: '#1677ff', fontSize: 22 }} /><Typography.Title level={4} style={{ margin: 0 }}>主站信息</Typography.Title></Space>
        <Typography.Text type="secondary">统一维护网站身份和公开访问地址，邮件链接、跨域校验及 SEO 功能会使用这里的配置。</Typography.Text>
      </div>
      <Button type="primary" icon={<SaveOutlined />} loading={saving} onClick={save}>保存配置</Button>
    </div>

    <Alert showIcon type="info" message="配置存储在 admin_settings，保存后无需重启后端；静态主站会在下一次构建时读取最新数据和 Gallery。公开域名必须能从互联网访问，并将 /api 转发到后端服务。" />

    <Form form={form} layout="vertical" initialValues={defaults} requiredMark="optional" component={false}>
    <Card loading={loading} title={<Space><GlobalOutlined />站点基础资料</Space>}>
        <Form.Item name="site_name" label="网站名称" rules={[{ required: true, message: '请输入网站名称' }]}>
          <Input placeholder="Starpleats" maxLength={120} />
        </Form.Item>
        <Form.Item
          name="public_url"
          label="公开域名"
          extra="只填写协议和域名，不要包含路径，例如 https://www.example.com"
          rules={[
            { required: true, message: '请输入公开域名' },
            { type: 'url', message: '请输入完整的 http 或 https 地址' },
          ]}
        >
          <Input prefix={<GlobalOutlined />} placeholder="https://www.example.com" />
        </Form.Item>
        <Form.Item name="wholesale_moq" label="批发购买 MOQ" extra="客户批发购买的全站最低起订量" rules={[{ required: true, message: '请输入批发购买 MOQ' }]}>
          <InputNumber min={1} precision={0} style={{ width: '100%' }} />
        </Form.Item>
        <Form.Item name="currency" label="站点默认币种" extra="填写 ISO 4217 三字母代码，如 USD；已有价格时需先清空或重定价才能切换。" rules={[{ required:true, pattern:/^[A-Za-z]{3}$/, message:'请输入三字母币种代码' }]}>
          <Input maxLength={3} style={{width:180}} placeholder="USD" />
        </Form.Item>
        <Typography.Title level={5}>社交媒体链接</Typography.Title>
        <Typography.Paragraph type="secondary">填写后会显示在前台页脚；留空的平台不会显示图标。</Typography.Paragraph>
        <Row gutter={16}>
          <Col xs={24} md={12}><Form.Item name={['social_links', 'tiktok']} label="TikTok" rules={[{ type: 'url', warningOnly: false, message: '请输入完整的 http 或 https 地址' }]}><Input prefix={<TikTokFilled />} placeholder="https://www.tiktok.com/@your-account" /></Form.Item></Col>
          <Col xs={24} md={12}><Form.Item name={['social_links', 'facebook']} label="Facebook" rules={[{ type: 'url', message: '请输入完整的 http 或 https 地址' }]}><Input prefix={<FacebookFilled />} placeholder="https://www.facebook.com/your-page" /></Form.Item></Col>
          <Col xs={24} md={12}><Form.Item name={['social_links', 'youtube']} label="YouTube" rules={[{ type: 'url', message: '请输入完整的 http 或 https 地址' }]}><Input prefix={<YoutubeFilled />} placeholder="https://www.youtube.com/@your-channel" /></Form.Item></Col>
          <Col xs={24} md={12}><Form.Item name={['social_links', 'linkedin']} label="LinkedIn" rules={[{ type: 'url', message: '请输入完整的 http 或 https 地址' }]}><Input prefix={<LinkedinFilled />} placeholder="https://www.linkedin.com/company/your-company" /></Form.Item></Col>
        </Row>
    </Card>

    <Card loading={loading} title="首页量化数据">
      <Typography.Paragraph type="secondary">最多 6 项，按列表顺序展示。英文为基准；其他语言的数值和 label 可分别配置，留空时使用英文。删除全部项目可隐藏数据区。</Typography.Paragraph>
      <Form.List name="homepage_metrics">{(fields, { add, move, remove }) => <Space direction="vertical" style={{ width: '100%' }}>
        {fields.map((field, index) => <Card key={field.key} size="small" title={`数据 ${index + 1}`} extra={<Space>
          <Button size="small" disabled={index === 0} onClick={() => move(index, index - 1)}>上移</Button>
          <Button size="small" disabled={index === fields.length - 1} onClick={() => move(index, index + 1)}>下移</Button>
          <Button type="text" danger icon={<DeleteOutlined />} aria-label={`删除数据 ${index + 1}`} onClick={() => remove(field.name)} />
        </Space>}>
          <Form.Item name={[field.name, 'icon']} label="图标" rules={[{ required: true }]}><Select options={[
            { value: 'experience', label: '年限' }, { value: 'moq', label: '起订量' }, { value: 'brands', label: '品牌' }, { value: 'staff', label: '员工' }, { value: 'machines', label: '设备' }, { value: 'output', label: '产量' },
          ]} /></Form.Item>
          <Tabs items={languages.map((language, translationIndex) => {
            const path = [field.name, 'translations', translationIndex]
            return { key: language.code, label: `${language.native_name || language.name} (${language.code})`, forceRender: true, children: <>
              <Form.Item name={[...path, 'locale']} initialValue={language.code} hidden><Input /></Form.Item>
              <Row gutter={16}>
                <Col xs={24} md={8}><Form.Item name={[...path, 'value']} label="显示数值" rules={[{ required: language.code === 'en', message: '请输入英文数值' }]}><Input maxLength={32} placeholder="1,000,000+" /></Form.Item></Col>
                <Col xs={24} md={16}><Form.Item name={[...path, 'label']} label="Label / 说明" rules={[{ required: language.code === 'en', message: '请输入英文说明' }]}><Input maxLength={120} placeholder="Annual Output" /></Form.Item></Col>
              </Row>
            </> }
          })} />
        </Card>)}
        <Button icon={<PlusOutlined />} disabled={fields.length >= 6 || !languages.length} onClick={() => add({ icon: 'experience', translations: languages.map(language => ({ locale: language.code, value: '', label: '' })) })}>添加数据</Button>
      </Space>}</Form.List>
    </Card>

    <Card loading={loading} title={<Space wrap><span>首页与 About 实拍图 Gallery</span><Form.Item name="gallery_images_enabled" valuePropName="checked" noStyle><Switch aria-label="显示首页与 About 实拍图 Gallery" checkedChildren="显示" unCheckedChildren="隐藏" /></Form.Item></Space>} extra={<Typography.Text type="secondary">首页和 About 页按列表顺序展示，最多 30 张</Typography.Text>}>
        <Typography.Paragraph type="secondary">默认关闭；开启后在首页和 About 页展示已配置的实拍图。</Typography.Paragraph>
        <Form.List name="gallery_images">
          {(fields, { add, move, remove }) => <div className="gallery-editor-strip">
            {fields.map((field, index) => <Card
              key={field.key}
              size="small"
              className={`gallery-editor-card${dragTarget?.kind === 'image' && dragTarget.index === index ? ' is-drag-target' : ''}`}
              title={<Space size={6}><span className="gallery-drag-handle" draggable onDragStart={(event) => startDragging(event, 'image', index)} onDragEnd={finishDragging} aria-label={`拖拽图片 ${index + 1} 排序`}><HolderOutlined /></span><span>图片 {index + 1}</span></Space>}
              extra={<Space size={2}>
                <Button type="text" danger icon={<DeleteOutlined />} aria-label={`删除图片 ${index + 1}`} onClick={() => remove(field.name)} />
              </Space>}
              onDragOver={(event) => { event.preventDefault(); event.dataTransfer.dropEffect = 'move'; setDragTarget({ kind: 'image', index }) }}
              onDrop={(event) => dropItem(event, 'image', index, move)}
            >
              <Form.Item noStyle shouldUpdate={(previous, current) => previous.gallery_images?.[field.name]?.url !== current.gallery_images?.[field.name]?.url || previous.gallery_images?.[field.name]?.alt !== current.gallery_images?.[field.name]?.alt}>
                {() => {
                  const url = form.getFieldValue(['gallery_images', field.name, 'url'])
                  return <div className="gallery-media-preview">
                    {url ? <Image
                      src={publicFileURL(url)}
                      alt={form.getFieldValue(['gallery_images', field.name, 'alt']) || `图片 ${index + 1}`}
                      preview={{ mask: '点击预览大图' }}
                      rootClassName="gallery-preview-image"
                    /> : <Empty image={<PictureOutlined />} description="选择图片后在此预览" />}
                  </div>
                }}
              </Form.Item>
              <Form.Item name={[field.name, 'alt']} label="替代文本" extra="用于无障碍访问和图片 SEO">
                <Input placeholder="例如：产品细节与包装展示" maxLength={240} />
              </Form.Item>
              <Form.Item name={[field.name, 'url']} label="图片文件" rules={[{ required: true, message: '请选择图片' }]}>
                <FilePicker accept="image/*" maxSize={15} />
              </Form.Item>
            </Card>)}
            <button type="button" className="gallery-add-card" disabled={fields.length >= 30} onClick={() => add({ url: '', alt: '' })}><PlusOutlined /><span>添加图片</span></button>
          </div>}
        </Form.List>
    </Card>

    <Card loading={loading} title={<Space wrap><span>首页视频 Gallery</span><Form.Item name="gallery_videos_enabled" valuePropName="checked" noStyle><Switch aria-label="显示首页视频 Gallery" checkedChildren="显示" unCheckedChildren="隐藏" /></Form.Item></Space>} extra={<Typography.Text type="secondary">支持本地视频、YouTube 和 iframe</Typography.Text>}>
        <Typography.Paragraph type="secondary">默认关闭；开启后在首页展示已配置的视频。两个开关都关闭时，前台整个 Gallery 区域不显示。</Typography.Paragraph>
        <Form.List name="gallery_videos">
          {(fields, { add, move, remove }) => <div className="gallery-editor-strip">
            {fields.map((field, index) => <Card
              key={field.key}
              size="small"
              className={`gallery-editor-card gallery-video-card${dragTarget?.kind === 'video' && dragTarget.index === index ? ' is-drag-target' : ''}`}
              title={<Space size={6}><span className="gallery-drag-handle" draggable onDragStart={(event) => startDragging(event, 'video', index)} onDragEnd={finishDragging} aria-label={`拖拽视频 ${index + 1} 排序`}><HolderOutlined /></span><span>视频 {index + 1}</span></Space>}
              extra={<Space size={2}>
                <Button type="text" danger icon={<DeleteOutlined />} aria-label={`删除视频 ${index + 1}`} onClick={() => remove(field.name)} />
              </Space>}
              onDragOver={(event) => { event.preventDefault(); event.dataTransfer.dropEffect = 'move'; setDragTarget({ kind: 'video', index }) }}
              onDrop={(event) => dropItem(event, 'video', index, move)}
            >
              <Form.Item noStyle shouldUpdate={(previous, current) => previous.gallery_videos?.[field.name]?.url !== current.gallery_videos?.[field.name]?.url || previous.gallery_videos?.[field.name]?.poster !== current.gallery_videos?.[field.name]?.poster}>
                {() => {
                  const url = form.getFieldValue(['gallery_videos', field.name, 'url'])
                  const poster = form.getFieldValue(['gallery_videos', field.name, 'poster'])
                  const source = videoSource(url)
                  return <div className="gallery-media-preview">
                    {!source.src ? <Empty image={<VideoCameraOutlined />} description="输入地址后在此预览" />
                      : source.embedded ? <iframe src={source.src} title={`视频 ${index + 1} 预览`} allow="accelerometer; autoplay; clipboard-write; encrypted-media; gyroscope; picture-in-picture" allowFullScreen />
                        : <video src={source.src} poster={publicFileURL(poster) || undefined} controls preload="metadata" />}
                  </div>
                }}
              </Form.Item>
              <Form.Item name={[field.name, 'title']} label="视频标题">
                <Input placeholder="例如：产品质量检验过程" maxLength={200} />
              </Form.Item>
              <Form.Item
                name={[field.name, 'url']}
                label="视频地址或 iframe 代码"
                extra={<Space wrap><span>YouTube 链接自动使用 iframe 播放，保存时保留原链接；也支持完整 iframe 代码或 MP4/WebM 地址</span><FilePicker buttonOnly buttonText="从文件管理器选择" accept="video/*" maxSize={500} onChange={(url) => form.setFieldValue(['gallery_videos', field.name, 'url'], url)} /></Space>}
                rules={[{ required: true, message: '请输入视频地址或选择视频文件' }]}
              >
                <Input.TextArea autoSize={{ minRows: 2, maxRows: 4 }} placeholder="https://www.youtube.com/watch?v=… 或 <iframe …></iframe>" />
              </Form.Item>
              <Form.Item name={[field.name, 'poster']} label="封面图（本地视频可选）">
                <FilePicker accept="image/*" maxSize={15} />
              </Form.Item>
            </Card>)}
            <button type="button" className="gallery-add-card" disabled={fields.length >= 30} onClick={() => add({ url: '', poster: '', title: '' })}><PlusOutlined /><span>添加视频</span></button>
          </div>}
        </Form.List>
    </Card>
    </Form>
  </Space>
}
