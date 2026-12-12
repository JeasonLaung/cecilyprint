// 登录页：用户名 + 密码，成功后跳转总览
import { useEffect, useRef, useState } from 'react'
import { useNavigate, useLocation } from 'react-router-dom'
import { Card, Form, Input, Button, Typography, Alert, Space } from 'antd'
import { LockOutlined, UserOutlined } from '@ant-design/icons'
import { login } from '../api/auth'
import client from '../api/client'

type CaptchaConfig = { mode: 'off' | 'image' | 'recaptcha_v2' | 'recaptcha_v3'; site_key: string }
type Recaptcha = { render: (element: HTMLElement, options: { sitekey: string }) => number; getResponse: (id: number) => string; reset: (id: number) => void; ready: (callback: () => void) => void; execute: (key: string, options: { action: string }) => Promise<string> }
declare global { interface Window { grecaptcha?: Recaptcha } }

export default function Login() {
  const [form] = Form.useForm()
  const [loading, setLoading] = useState(false)
  const [err, setErr] = useState('')
  const [captcha, setCaptcha] = useState<CaptchaConfig>({ mode: 'off', site_key: '' })
  const [captchaReady, setCaptchaReady] = useState(false)
  const [challenge, setChallenge] = useState<{ id: string; image: string } | null>(null)
  const [code, setCode] = useState('')
  const widget = useRef<HTMLDivElement>(null)
  const widgetID = useRef<number | null>(null)
  const nav = useNavigate()
  const loc = useLocation()
  const requestedPath = (loc.state as { from?: string } | null)?.from || '/dashboard'
  // Only accept an internal application path; notification links never redirect off-site.
  const from = requestedPath.startsWith('/') && !requestedPath.startsWith('//') ? requestedPath : '/dashboard'

  async function refreshImage() {
    const { data } = await client.post('/public/form-captcha/challenge')
    if (data.code !== 0) throw new Error(data.message)
    setChallenge(data.data)
    setCode('')
  }

  useEffect(() => {
    let active = true
    client.get('/public/form-captcha/config').then(async ({ data }) => {
      if (!active || data.code !== 0) return
      const config = data.data as CaptchaConfig
      setCaptcha(config)
      if (config.mode === 'image') { await refreshImage(); setCaptchaReady(true) }
      if (config.mode === 'off') setCaptchaReady(true)
      if (config.mode === 'recaptcha_v2' || config.mode === 'recaptcha_v3') {
        const script = document.createElement('script')
        script.src = `https://www.google.com/recaptcha/api.js?render=${config.mode === 'recaptcha_v3' ? encodeURIComponent(config.site_key) : 'explicit'}`
        script.async = true
        script.onload = () => window.grecaptcha?.ready(() => {
          if (active && config.mode === 'recaptcha_v2' && widget.current && widgetID.current === null) widgetID.current = window.grecaptcha!.render(widget.current, { sitekey: config.site_key })
          if (active) setCaptchaReady(true)
        })
        script.onerror = () => { if (active) setErr('无法加载 reCAPTCHA，请刷新页面') }
        document.head.append(script)
      }
    }).catch(error => { if (active) setErr((error as Error).message || '无法加载验证设置') })
    return () => { active = false }
  }, [])

  async function submit(values: { username: string; password: string }) {
    setErr('')
    setLoading(true)
    try {
      const proof: Record<string, string> = {}
      if (captcha.mode === 'image') {
        if (!challenge?.id || !code) throw new Error('请输入图片验证码')
        proof.captcha_id = challenge.id
        proof.captcha_code = code
      } else if (captcha.mode === 'recaptcha_v2') {
        const token = widgetID.current === null ? '' : window.grecaptcha?.getResponse(widgetID.current)
        if (!token) throw new Error('请完成 reCAPTCHA 验证')
        proof.recaptcha_token = token
      } else if (captcha.mode === 'recaptcha_v3') {
        if (!window.grecaptcha) throw new Error('reCAPTCHA 尚未加载')
        proof.recaptcha_token = await window.grecaptcha.execute(captcha.site_key, { action: 'login' })
      }
      await login(values.username, values.password, proof)
      nav(from, { replace: true })
    } catch (e) {
      setErr((e as Error).message || '登录失败')
      if (captcha.mode === 'image') void refreshImage().catch(() => setErr('无法刷新验证码'))
      if (captcha.mode === 'recaptcha_v2' && widgetID.current !== null) window.grecaptcha?.reset(widgetID.current)
    } finally {
      setLoading(false)
    }
  }

  return (
    <div
      style={{
        minHeight: '100vh',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        background: 'linear-gradient(135deg, #f5f7fa 0%, #e4ecfb 100%)',
      }}
    >
      <Card style={{ width: 400, maxWidth: 'calc(100vw - 32px)', boxShadow: '0 8px 32px rgba(16,24,40,.08)' }}>
        <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          <Typography.Title level={3} style={{ margin: 0, textAlign: 'center' }}>
            <img src="/brand/starpleats-horizontal.png" width={1156} height={208} alt="STARPLEATS" style={{ display: 'block', width: 264, maxWidth: '100%', height: 'auto', margin: '0 auto' }} />
          </Typography.Title>
          <Typography.Text type="secondary" style={{ display: 'block', textAlign: 'center' }}>
            B2B 管理后台
          </Typography.Text>
          {err && <Alert type="error" message={err} showIcon closable onClose={() => setErr('')} />}
          <Form form={form} layout="vertical" onFinish={submit} autoComplete="off">
            <Form.Item
              name="username"
              label="用户名"
              rules={[{ required: true, message: '请输入用户名' }]}
            >
              <Input prefix={<UserOutlined />} placeholder="请输入用户名" autoComplete="username" />
            </Form.Item>
            <Form.Item
              name="password"
              label="密码"
              rules={[{ required: true, message: '请输入密码' }]}
            >
              <Input.Password prefix={<LockOutlined />} placeholder="******" autoComplete="current-password" />
            </Form.Item>
            {captcha.mode === 'image' && <Form.Item label="图片验证码"><Space direction="vertical"><Space><img src={challenge?.image} alt="验证码" width={180} height={60} /><Button onClick={() => void refreshImage()}>换一张</Button></Space><Input value={code} onChange={event => setCode(event.target.value)} inputMode="numeric" maxLength={6} autoComplete="off" />{challenge && <audio controls src={`/api/public/form-captcha/audio/${challenge.id}`} />}</Space></Form.Item>}
            {captcha.mode === 'recaptcha_v2' && <div ref={widget} style={{ marginBottom: 16 }} />}
            <Button type="primary" htmlType="submit" loading={loading} disabled={!captchaReady} block size="large">
              登录
            </Button>
          </Form>
        </Space>
      </Card>
    </div>
  )
}
