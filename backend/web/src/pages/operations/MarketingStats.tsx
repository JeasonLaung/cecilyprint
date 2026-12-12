import { EyeOutlined, LinkOutlined, MailOutlined, ReloadOutlined } from '@ant-design/icons'
import { Button, Card, Col, Empty, Row, Segmented, Select, Space, Statistic, Typography, message } from 'antd'
import * as echarts from 'echarts/core'
import { LineChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import { useEffect, useRef, useState } from 'react'
import { getMarketingStats, type MarketingStats } from '../../api/marketing'

echarts.use([LineChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer])

function TrendChart({ data }: { data: MarketingStats['trend'] }) {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!ref.current || data.length === 0) return
    const chart = echarts.init(ref.current)
    chart.setOption({
      color: ['#1677ff', '#13c2c2', '#722ed1'],
      tooltip: { trigger: 'axis' },
      legend: { data: ['发送', '打开', '点击'], top: 0 },
      grid: { left: 42, right: 20, top: 46, bottom: 36 },
      xAxis: { type: 'category', boundaryGap: false, data: data.map((item) => item.date.slice(5)), axisLine: { lineStyle: { color: '#d9d9d9' } } },
      yAxis: { type: 'value', minInterval: 1, splitLine: { lineStyle: { color: '#f0f0f0' } } },
      series: [
        { name: '发送', type: 'line', smooth: true, symbol: 'circle', areaStyle: { opacity: 0.08 }, data: data.map((item) => item.sent) },
        { name: '打开', type: 'line', smooth: true, symbol: 'circle', areaStyle: { opacity: 0.06 }, data: data.map((item) => item.opened) },
        { name: '点击', type: 'line', smooth: true, symbol: 'circle', areaStyle: { opacity: 0.05 }, data: data.map((item) => item.clicked) },
      ],
    })
    const resize = () => chart.resize()
    window.addEventListener('resize', resize)
    return () => { window.removeEventListener('resize', resize); chart.dispose() }
  }, [data])
  return <div ref={ref} style={{ width: '100%', minWidth: 620, height: 380 }} />
}

export default function MarketingStatsPage() {
  const [days, setDays] = useState<7 | 30 | 90>(30)
  const [type, setType] = useState<string>()
  const [stats, setStats] = useState<MarketingStats>()
  const [loading, setLoading] = useState(true)

  async function load() {
    setLoading(true)
    try {
      setStats(await getMarketingStats(days, type))
    } catch (error) {
      message.error((error as Error).message)
    } finally {
      setLoading(false)
    }
  }
  useEffect(() => {
    let cancelled = false
    getMarketingStats(days, type)
      .then((result) => { if (!cancelled) setStats(result) })
      .catch((error) => { if (!cancelled) message.error((error as Error).message) })
      .finally(() => { if (!cancelled) setLoading(false) })
    return () => { cancelled = true }
  }, [days, type])
  const summary = stats?.summary

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    <div className="content-editor-header">
      <div>
        <Typography.Title level={4} style={{ margin: 0 }}>发送邮件统计</Typography.Title>
        <Typography.Text type="secondary">按发送来源、首次打开和首次点击统计邮件触达效果。</Typography.Text>
      </div>
      <Space>
        <Select allowClear placeholder="全部来源" value={type} style={{ width: 140 }} onChange={(value) => { setLoading(true); setType(value) }} options={[{ value: 'email_draft', label: '草稿箱' }, { value: 'marketing', label: '营销活动' }, { value: 'inventory_prices', label: '价格广播' }, { value: 'template_test', label: '模板测试' }]} />
        <Segmented value={days} onChange={(value) => { setLoading(true); setDays(value as 7 | 30 | 90) }} options={[{ label: '近 7 天', value: 7 }, { label: '近 30 天', value: 30 }, { label: '近 90 天', value: 90 }]} />
        <Button icon={<ReloadOutlined />} loading={loading} onClick={() => load()}>刷新</Button>
      </Space>
    </div>
    <Row gutter={[16, 16]}>
      <Col xs={24} sm={12} xl={6}><Card loading={loading}><Statistic title="发送成功" value={summary?.sent || 0} prefix={<MailOutlined />} /></Card></Col>
      <Col xs={24} sm={12} xl={6}><Card loading={loading}><Statistic title="独立打开" value={summary?.opened || 0} suffix={`/ ${summary?.open_rate.toFixed(1) || '0.0'}%`} prefix={<EyeOutlined />} /></Card></Col>
      <Col xs={24} sm={12} xl={6}><Card loading={loading}><Statistic title="独立点击" value={summary?.clicked || 0} suffix={`/ ${summary?.click_rate.toFixed(1) || '0.0'}%`} prefix={<LinkOutlined />} /></Card></Col>
      <Col xs={24} sm={12} xl={6}><Card loading={loading}><Statistic title="互动总次数" value={(summary?.total_opens || 0) + (summary?.total_clicks || 0)} suffix={`打开 ${summary?.total_opens || 0} · 点击 ${summary?.total_clicks || 0}`} /></Card></Col>
    </Row>
    <Card title="发送与互动趋势" loading={loading}>
      {stats?.trend.length ? <div style={{ width: '100%', overflowX: 'auto' }}><TrendChart data={stats.trend} /></div> : <Empty description="暂无发送数据" />}
    </Card>
    <Typography.Text type="secondary">提示：部分邮箱客户端会拦截图片或预加载邮件，打开数据可能存在偏差；点击数据通常更可靠。</Typography.Text>
  </Space>
}
