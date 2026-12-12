import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Alert, Button, Card, Col, Empty, Progress, Row, Segmented, Skeleton, Space, Statistic, Tag, Typography } from 'antd'
import { ApiOutlined, CheckCircleFilled, DatabaseOutlined, FileTextOutlined, GlobalOutlined, MessageOutlined, ReloadOutlined, RobotOutlined, SearchOutlined, ShoppingOutlined } from '@ant-design/icons'
import * as echarts from 'echarts/core'
import { BarChart, LineChart, PieChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent, GraphicComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import type { ComposeOption } from 'echarts/core'
import type { BarSeriesOption, LineSeriesOption, PieSeriesOption } from 'echarts/charts'
import type { GridComponentOption, LegendComponentOption, TooltipComponentOption, GraphicComponentOption } from 'echarts/components'
import dayjs from 'dayjs'
import client from '../api/client'
import { listContent, type ContentEntry } from '../api/content'
import { products as listCatalogProducts, categories as listCatalogCategories, type Product } from '../api/catalog'
import { listInquiries } from '../api/inquiries'
import { getCrawlerStats, getSiteAudit, listCitationMonitors, listCitationRuns, listSettings, type CrawlerStats, type SEOCitationRun, type SEOSetting, type SiteAuditResult } from '../api/seo'

const { Text, Title } = Typography
echarts.use([BarChart, LineChart, PieChart, GridComponent, LegendComponent, TooltipComponent, GraphicComponent, CanvasRenderer])
type EChartsOption = ComposeOption<BarSeriesOption | LineSeriesOption | PieSeriesOption | GridComponentOption | LegendComponentOption | TooltipComponentOption | GraphicComponentOption>

interface Health { status: string; env: string; version: string; mysql: string; redis: string }
interface DashboardSnapshot {
  health: Health | null
  products: Product[]
  productTotal: number
  categoryTotal: number
  blogs: ContentEntry[]
  blogTotal: number
  knowledge: ContentEntry[]
  knowledgeTotal: number
  settings: SEOSetting[]
  audit: SiteAuditResult | null
  crawlers: CrawlerStats
  citationRuns: SEOCitationRun[]
  citationRunTotal: number
  monitorTotal: number
  inquiryTotal: number
  processedInquiryTotal: number
}

const EMPTY_SNAPSHOT: DashboardSnapshot = {
  health: null, products: [], productTotal: 0, categoryTotal: 0,
  blogs: [], blogTotal: 0, knowledge: [], knowledgeTotal: 0, settings: [], audit: null,
  crawlers: { total_count: 0, top_crawlers: [], top_paths: [], trend: [] }, citationRuns: [], citationRunTotal: 0, monitorTotal: 0,
  inquiryTotal: 0, processedInquiryTotal: 0,
}
const palette = ['#1677ff', '#36a269', '#d89614', '#6f5bd3', '#08979c', '#d46b08']
const axisStyle = { color: '#98a2b3', fontSize: 11 }
const splitLine = { lineStyle: { color: '#edf1f5' } }

function Chart({ option, label, empty = false }: { option: EChartsOption; label: string; empty?: boolean }) {
  const host = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!host.current || empty) return
    const chart = echarts.init(host.current)
    chart.setOption(option)
    const observer = new ResizeObserver(() => chart.resize())
    observer.observe(host.current)
    return () => { observer.disconnect(); chart.dispose() }
  }, [empty, option])
  // ECharts 会直接管理容器子节点；状态切换时使用不同 key，避免 React 复用并清理同一个 DOM。
  if (empty) return <div key="empty" className="dashboard-chart dashboard-chart--empty"><Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="当前周期暂无数据" /></div>
  return <div key="chart" ref={host} className="dashboard-chart" role="img" aria-label={label} />
}

function percent(part: number, total: number) { return total ? Math.round((part / total) * 100) : 0 }
function contentCounts(items: ContentEntry[], total: number) {
  const published = items.filter((item) => item.status === 'published').length
  const draft = items.filter((item) => item.status === 'draft').length
  return { published, draft, disabled: Math.max(0, total - published - draft) }
}
function hasProductMeta(product: Product) {
  const english = product.translations?.find(item => item.locale === 'en')
  return Boolean(english?.meta_title?.trim() && english?.meta_description?.trim())
}

function KpiCard({ icon, title, value, detail, color, loading }: { icon: React.ReactNode; title: string; value: number | string; detail: string; color: string; loading: boolean }) {
  return <Card className="dashboard-kpi">
    <Skeleton loading={loading} active paragraph={{ rows: 1 }} title={{ width: '50%' }}>
      <div className="dashboard-kpi__head"><Text type="secondary">{title}</Text><span className="dashboard-kpi__icon" style={{ color, background: `${color}12` }}>{icon}</span></div>
      <Statistic value={value} valueStyle={{ fontSize: 28, lineHeight: 1.2, fontWeight: 650 }} />
      <div className="dashboard-kpi__detail"><span style={{ background: color }} /><Text type="secondary">{detail}</Text></div>
    </Skeleton>
  </Card>
}

export default function Dashboard() {
  const [snapshot, setSnapshot] = useState<DashboardSnapshot>(EMPTY_SNAPSHOT)
  const [range, setRange] = useState(30)
  const [loading, setLoading] = useState(true)
  const [warning, setWarning] = useState('')
  const [updatedAt, setUpdatedAt] = useState('')

  const load = useCallback(async () => {
    setLoading(true); setWarning('')
    const start = dayjs().subtract(range - 1, 'day').startOf('day').unix().toString()
    const end = dayjs().endOf('day').unix().toString()
    const failures: string[] = []
    const safe = async <T,>(name: string, request: Promise<T>, fallback: T): Promise<T> => {
      try { return await request } catch { failures.push(name); return fallback }
    }
    const [health, products, categories, blogs, knowledge, settings, audit, crawlers, citationRuns, monitors, inquiries, processedInquiries] = await Promise.all([
      safe<Health | null>('服务状态', client.get<Health>('/health', { baseURL: '' }).then((r) => r.data), null),
      safe('产品', listCatalogProducts(), [] as Product[]),
      safe('商品类目', listCatalogCategories(), []),
      safe('博客内容', listContent({ page: 1, size: 200, type: 'blog' }), { list: [], total: 0, page: 1, size: 200 }),
      safe('知识内容', listContent({ page: 1, size: 200, type: 'knowledge' }), { list: [], total: 0, page: 1, size: 200 }),
      safe('SEO 配置', listSettings(), [] as SEOSetting[]),
      safe<SiteAuditResult | null>('线上 SEO 检查', getSiteAudit(), null),
      safe('AI 爬虫统计', getCrawlerStats(start, end), EMPTY_SNAPSHOT.crawlers),
      safe('GEO 引用结果', listCitationRuns({ page: 1, size: 200 }), { list: [], total: 0, page: 1, size: 200 }),
      safe('GEO 监测任务', listCitationMonitors(), []),
      safe('全部询盘', listInquiries({ page: 1, size: 1 }), { list: [], total: 0, page: 1, size: 1 }),
      safe('已处理询盘', listInquiries({ page: 1, size: 1, status: 'processed' }), { list: [], total: 0, page: 1, size: 1 }),
    ])
    setSnapshot({
      health,
      products: products ?? [],
      productTotal: products?.length ?? 0,
      categoryTotal: categories?.length ?? 0,
      blogs: blogs.list ?? [],
      blogTotal: blogs.total ?? 0,
      knowledge: knowledge.list ?? [],
      knowledgeTotal: knowledge.total ?? 0,
      settings: settings ?? [],
      audit,
      crawlers: {
        total_count: crawlers?.total_count ?? 0,
        top_crawlers: crawlers?.top_crawlers ?? [],
        top_paths: crawlers?.top_paths ?? [],
        trend: crawlers?.trend ?? [],
      },
      citationRuns: citationRuns.list ?? [],
      citationRunTotal: citationRuns.total ?? 0,
      monitorTotal: monitors?.length ?? 0,
      inquiryTotal: inquiries.total ?? 0,
      processedInquiryTotal: processedInquiries.total ?? 0,
    })
    if (failures.length) setWarning(`${failures.join('、')}读取失败，其余报表已正常展示。`)
    setUpdatedAt(dayjs().format('HH:mm:ss')); setLoading(false)
  }, [range])

  useEffect(() => {
    const timer = window.setTimeout(() => void load(), 0)
    return () => window.clearTimeout(timer)
  }, [load])

  const activeProducts = snapshot.products.filter((item) => item.status === 'active').length
  const inactiveProducts = Math.max(0, snapshot.productTotal - activeProducts)
  const blog = contentCounts(snapshot.blogs, snapshot.blogTotal)
  const knowledge = contentCounts(snapshot.knowledge, snapshot.knowledgeTotal)
  const publishedContent = blog.published + knowledge.published
  const successfulRuns = snapshot.citationRuns.filter((item) => item.status === 'completed').length
  const mentionedRuns = snapshot.citationRuns.filter((item) => item.status === 'completed' && item.brand_mentioned).length
  const citationRate = percent(mentionedRuns, successfulRuns)
  const gscConnected = snapshot.settings.some((item) => item.key === 'seo.google_search_console.enabled' && item.value === 'true')
  const gaMeasurementID = snapshot.settings.find((item) => item.key === 'ga4.measurement_id')?.value.trim().toUpperCase() || ''
  const gaConnected = snapshot.settings.some((item) => item.key === 'analytics.enabled' && item.value === 'true') && /^G-[A-Z0-9]{4,20}$/.test(gaMeasurementID)
  const productMetaCount = snapshot.products.filter(hasProductMeta).length
  const productMetaRate = percent(productMetaCount, snapshot.products.length)
  const contentItems = [...snapshot.blogs, ...snapshot.knowledge]
  const publishedItems = contentItems.filter((item) => item.status === 'published')
  const contentMetaCount = publishedItems.filter((item) => item.seo_title.trim() && item.seo_description.trim()).length
  const contentMetaRate = percent(contentMetaCount, publishedItems.length)
  const seoChecks = snapshot.audit?.checks.filter((item) => item.category === 'SEO') ?? []
  const passedSeoChecks = seoChecks.filter((item) => item.passed).length
  const siteAuditRate = percent(passedSeoChecks, seoChecks.length)
  const connectedSources = [gscConnected, gaConnected, snapshot.crawlers.total_count > 0, snapshot.monitorTotal > 0].filter(Boolean).length
  const sourceRate = percent(connectedSources, 4)

  const productOption = useMemo<EChartsOption>(() => ({
    color: [palette[0], '#d9d9d9'], tooltip: { trigger: 'item', formatter: '{b}<br/>{c} 个（{d}%）' },
    legend: { bottom: 0, itemWidth: 10, itemHeight: 10, textStyle: axisStyle },
    series: [{ name: '产品状态', type: 'pie', radius: ['54%', '76%'], center: ['50%', '43%'], avoidLabelOverlap: true, padAngle: 2, itemStyle: { borderRadius: 5 }, label: { show: true, formatter: '{c}', fontSize: 13, fontWeight: 600 }, data: [{ name: '已上架', value: activeProducts }, { name: '未上架', value: inactiveProducts }] }],
  }), [activeProducts, inactiveProducts])

  const contentOption = useMemo<EChartsOption>(() => ({
    color: [palette[1], palette[2], '#d9d9d9'], tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' } },
    legend: { bottom: 0, itemWidth: 10, itemHeight: 10, textStyle: axisStyle }, grid: { left: 38, right: 12, top: 12, bottom: 44 },
    xAxis: { type: 'category', data: ['博客', '知识库'], axisLine: { lineStyle: { color: '#d9d9d9' } }, axisLabel: axisStyle },
    yAxis: { type: 'value', minInterval: 1, axisLabel: axisStyle, splitLine },
    series: [
      { name: '已发布', type: 'bar', stack: 'content', barMaxWidth: 46, data: [blog.published, knowledge.published], itemStyle: { borderRadius: [0, 0, 3, 3] } },
      { name: '草稿', type: 'bar', stack: 'content', data: [blog.draft, knowledge.draft] },
      { name: '已停用', type: 'bar', stack: 'content', data: [blog.disabled, knowledge.disabled], itemStyle: { borderRadius: [3, 3, 0, 0] } },
    ],
  }), [blog.disabled, blog.draft, blog.published, knowledge.disabled, knowledge.draft, knowledge.published])

  const dailyVisits = useMemo(() => {
    const values = new Map<string, number>()
    for (let i = range - 1; i >= 0; i -= 1) values.set(dayjs().subtract(i, 'day').format('MM-DD'), 0)
    snapshot.crawlers.trend.forEach((point) => {
      const key = dayjs(point.date).format('MM-DD')
      if (values.has(key)) values.set(key, point.count)
    })
    return [...values.entries()]
  }, [range, snapshot.crawlers.trend])

  const trafficOption = useMemo<EChartsOption>(() => ({
    color: [palette[4]], tooltip: { trigger: 'axis', valueFormatter: (value) => `${value} 次` }, grid: { left: 42, right: 18, top: 28, bottom: 30 },
    xAxis: { type: 'category', boundaryGap: false, data: dailyVisits.map(([date]) => date), axisLine: { lineStyle: { color: '#d9d9d9' } }, axisLabel: { ...axisStyle, interval: range > 30 ? 13 : range > 7 ? 4 : 0 } },
    yAxis: { type: 'value', minInterval: 1, axisLabel: axisStyle, splitLine },
    series: [{ name: 'AI 爬虫访问', type: 'line', smooth: 0.35, symbol: 'circle', showSymbol: range <= 7, data: dailyVisits.map(([, value]) => value), lineStyle: { width: 3 }, areaStyle: { color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [{ offset: 0, color: 'rgba(19,194,194,.28)' }, { offset: 1, color: 'rgba(19,194,194,.02)' }]) } }],
  }), [dailyVisits, range])

  const crawlerOption = useMemo<EChartsOption>(() => {
    const rows = snapshot.crawlers.top_crawlers.slice(0, 6).reverse()
    return { color: [palette[3]], tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' }, valueFormatter: (value) => `${value} 次` }, grid: { left: 90, right: 24, top: 8, bottom: 24 }, xAxis: { type: 'value', minInterval: 1, axisLabel: axisStyle, splitLine }, yAxis: { type: 'category', data: rows.map((row) => row.name), axisLine: { show: false }, axisTick: { show: false }, axisLabel: { ...axisStyle, width: 76, overflow: 'truncate' } }, series: [{ type: 'bar', data: rows.map((row) => row.count), barMaxWidth: 18, itemStyle: { borderRadius: [0, 5, 5, 0] }, label: { show: true, position: 'right', color: '#595959' } }] }
  }, [snapshot.crawlers.top_crawlers])

  const citationOption = useMemo<EChartsOption>(() => ({
    color: [palette[1], '#e8e8e8'], tooltip: { trigger: 'item', formatter: '{b}<br/>{c} 次（{d}%）' }, legend: { bottom: 0, itemWidth: 10, itemHeight: 10, textStyle: axisStyle },
    graphic: [{ type: 'text', left: 'center', top: '35%', style: { text: `${citationRate}%`, fill: '#262626', fontSize: 24, fontWeight: 600 } }, { type: 'text', left: 'center', top: '48%', style: { text: '品牌命中率', fill: '#8c8c8c', fontSize: 11 } }],
    series: [{ type: 'pie', radius: ['58%', '77%'], center: ['50%', '42%'], label: { show: false }, padAngle: 2, itemStyle: { borderRadius: 5 }, data: [{ name: '提及品牌', value: mentionedRuns }, { name: '未提及', value: Math.max(0, successfulRuns - mentionedRuns) }] }],
  }), [citationRate, mentionedRuns, successfulRuns])

  const hasVisitTrend = snapshot.crawlers.trend.length > 0
  const hasCrawlerRanking = snapshot.crawlers.top_crawlers.length > 0
  const hasCitationRuns = successfulRuns > 0
  const seoRows = [
    ['产品自定义 Meta', productMetaRate, `${productMetaCount}/${snapshot.products.length}`],
    ['已发布内容自定义 Meta', contentMetaRate, `${contentMetaCount}/${publishedItems.length}`],
    ['线上 SEO 技术检查', siteAuditRate, `${passedSeoChecks}/${seoChecks.length}`],
    ['数据源接入', sourceRate, `${connectedSources}/4`],
  ] as const

  return <div className="dashboard-page">
    <div className="dashboard-header">
      <div><Title level={3}>数据总览</Title><Text type="secondary">集中查看产品内容、搜索表现与 AI 可发现性</Text></div>
      <Space wrap className="dashboard-actions">
        {snapshot.health && <Space size={4} className="dashboard-health"><Tag bordered={false} icon={<DatabaseOutlined />} color={snapshot.health.mysql === 'ok' ? 'success' : 'default'}>MySQL 正常</Tag><Tag bordered={false} icon={<ApiOutlined />} color={snapshot.health.redis === 'ok' ? 'success' : 'default'}>Redis 正常</Tag></Space>}
        <Text type="secondary" className="dashboard-updated">{updatedAt ? `更新于 ${updatedAt}` : ''}</Text><Button type="primary" icon={<ReloadOutlined />} loading={loading} onClick={() => void load()}>刷新数据</Button>
      </Space>
    </div>
    {warning && <Alert type="warning" showIcon closable message="部分数据暂不可用" description={warning} />}
    <div className="dashboard-kpi-grid">
      <KpiCard loading={loading} icon={<ShoppingOutlined />} title="产品总数" value={snapshot.productTotal} detail={`${snapshot.categoryTotal} 个类目 · ${activeProducts} 个已上架`} color={palette[0]} />
      <KpiCard loading={loading} icon={<FileTextOutlined />} title="已发布内容" value={publishedContent} detail={`${snapshot.blogTotal} 篇博客 · ${snapshot.knowledgeTotal} 篇知识`} color={palette[1]} />
      <KpiCard loading={loading} icon={<RobotOutlined />} title={`${range} 天 AI 访问`} value={snapshot.crawlers.total_count} detail={`${snapshot.crawlers.top_crawlers.length} 类爬虫被识别`} color={palette[3]} />
      <KpiCard loading={loading} icon={<GlobalOutlined />} title="GEO 品牌命中率" value={`${citationRate}%`} detail={`${snapshot.monitorTotal} 个任务 · ${snapshot.citationRunTotal} 次采样`} color={palette[4]} />
      <KpiCard loading={loading} icon={<MessageOutlined />} title="询盘处理" value={`${snapshot.processedInquiryTotal}/${snapshot.inquiryTotal}`} detail="已处理询盘 / 全部询盘" color={palette[5]} />
    </div>
    <Row gutter={[16, 16]}>
      <Col xs={24} xl={16}><Card className="dashboard-report dashboard-report--traffic" title={<span className="dashboard-card-title"><RobotOutlined /> AI 爬虫访问趋势</span>} extra={<Segmented size="small" value={range} options={[{ label: '7 天', value: 7 }, { label: '30 天', value: 30 }, { label: '90 天', value: 90 }]} onChange={(value) => setRange(Number(value))} />}><Chart option={trafficOption} label={`最近 ${range} 天 AI 爬虫访问趋势`} empty={!loading && !hasVisitTrend} /></Card></Col>
      <Col xs={24} xl={8}><Card className="dashboard-report dashboard-report--traffic" title={<span className="dashboard-card-title"><SearchOutlined /> 搜索与访问接入</span>}>
        <div className="dashboard-source-list">
          <div className="dashboard-source-row"><span className={`dashboard-source-icon ${gscConnected ? 'is-ready' : ''}`}><SearchOutlined /></span><div><Text strong>自然搜索点击量</Text><Text type="secondary">Google Search Console</Text></div><Tag bordered={false} color={gscConnected ? 'success' : 'default'}>{gscConnected ? '已配置' : '待接入'}</Tag></div>
          <div className="dashboard-source-row"><span className={`dashboard-source-icon ${gaConnected ? 'is-ready' : ''}`}><GlobalOutlined /></span><div><Text strong>页面访问与会话</Text><Text type="secondary">Google Analytics 4</Text></div><Tag bordered={false} color={gaConnected ? 'success' : 'default'}>{gaConnected ? '已配置' : '待接入'}</Tag></div>
        </div>
        <div className="dashboard-source-note"><Text type="secondary">点击量与会话图表将在同步接口接入后展示真实趋势，当前不使用模拟数据。</Text></div>
      </Card></Col>
    </Row>
    <Row gutter={[16, 16]}>
      <Col xs={24} lg={8}><Card className="dashboard-report" title={<span className="dashboard-card-title"><ShoppingOutlined /> 产品状态</span>} extra={<Text type="secondary">{snapshot.categoryTotal} 个类目</Text>}><Chart option={productOption} label="已上架与未上架产品占比" empty={!loading && snapshot.productTotal === 0} /></Card></Col>
      <Col xs={24} lg={8}><Card className="dashboard-report" title={<span className="dashboard-card-title"><FileTextOutlined /> 内容发布结构</span>}><Chart option={contentOption} label="博客与知识内容的发布状态" empty={!loading && snapshot.blogTotal + snapshot.knowledgeTotal === 0} /></Card></Col>
      <Col xs={24} lg={8}><Card className="dashboard-report" title={<span className="dashboard-card-title"><SearchOutlined /> SEO 完整度</span>}><div className="dashboard-progress-list">{seoRows.map(([label, value, count]) => <div className="dashboard-progress-row" key={label}><div><Text>{label}</Text><Text type="secondary">{count}</Text></div><Progress percent={value} size="small" strokeColor={value >= 80 ? palette[1] : value >= 50 ? palette[0] : palette[2]} /></div>)}</div></Card></Col>
    </Row>
    <Row gutter={[16, 16]}>
      <Col xs={24} lg={12}><Card className="dashboard-report" title={<span className="dashboard-card-title"><RobotOutlined /> GEO 爬虫来源</span>} extra={<Tag bordered={false} color="blue">TOP 6</Tag>}><Chart option={crawlerOption} label="AI 爬虫访问来源排名" empty={!loading && !hasCrawlerRanking} /></Card></Col>
      <Col xs={24} lg={6}><Card className="dashboard-report" title={<span className="dashboard-card-title"><GlobalOutlined /> AI 引用表现</span>}><Chart option={citationOption} label={`GEO 品牌命中率 ${citationRate}%`} empty={!loading && !hasCitationRuns} /></Card></Col>
      <Col xs={24} lg={6}><Card className="dashboard-report" title={<span className="dashboard-card-title"><CheckCircleFilled /> 热门抓取页面</span>} extra={<Tag bordered={false}>TOP 5</Tag>}>
        {snapshot.crawlers.top_paths.length ? <div className="dashboard-path-list">{snapshot.crawlers.top_paths.slice(0, 5).map((item, index) => { const max = snapshot.crawlers.top_paths[0]?.count || 1; return <div className="dashboard-path-row" key={item.name}><div><Text className="dashboard-path-name" ellipsis={{ tooltip: item.name }}>{item.name}</Text><Text type="secondary">{item.count} 次</Text></div><Progress percent={Math.round((item.count / max) * 100)} showInfo={false} size="small" strokeColor={palette[index % palette.length]} /></div> })}</div> : <div className="dashboard-list-empty"><Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无抓取页面" /></div>}
      </Card></Col>
    </Row>
  </div>
}
