import { Form, Input, InputNumber, Select, Typography } from 'antd'
import type { SiteMailbox } from '../../api/siteMail'

export default function RelaymeMailboxFields({ editing }: { editing?: SiteMailbox }) {
  const provider = Form.useWatch('provider')
  return <>
    <Typography.Title level={5}>{provider === 'quguo' ? '趣果 API 发信' : '趣果 / Relayme 回调凭据'}</Typography.Title>
    {provider === 'quguo' && <Form.Item name="relayme_api_url" label="趣果 API 根地址" extra="发信请求将提交至此地址的 /api/external/v1/emails。" rules={[{ required: true, type: 'url', message: '请输入趣果 API 根地址' }]}><Input placeholder="http://mail.example.com/" /></Form.Item>}
    <Form.Item name="relayme_key_id" label="趣果 API Key ID"><Input /></Form.Item>
    <Form.Item name="relayme_secret" label={editing?.relayme_secret_configured ? '趣果 API Secret（留空保持原值）' : '趣果 API Secret'} extra="发信时自动组合为 Key ID.Secret；密钥保存后不会明文显示。"><Input.Password autoComplete="new-password" /></Form.Item>
    <Typography.Title level={5}>趣果收件归档</Typography.Title>
    <Typography.Paragraph type="secondary">收件回调：/api/callback/quguo_mail；投递回调：/api/callback/quguo_notify。收到回调后通过 IMAP 归档邮件。</Typography.Paragraph>
    <Form.Item name="imap_host" label="IMAP 服务器"><Input /></Form.Item>
    <Form.Item name="imap_port" label="IMAP 端口"><InputNumber min={1} max={65535} /></Form.Item>
    <Form.Item name="imap_username" label="IMAP 用户名"><Input /></Form.Item>
    <Form.Item name="imap_password" label={editing?.imap_password_configured ? 'IMAP 密码（留空保持原值）' : 'IMAP 密码'}><Input.Password autoComplete="new-password" /></Form.Item>
    <Form.Item name="imap_encryption" label="IMAP 加密"><Select options={[{ value: 'tls', label: 'SSL/TLS' }, { value: 'starttls', label: 'STARTTLS' }]} /></Form.Item>
    <Form.Item name="imap_cert_sha256" label="IMAP 证书 SHA-256 指纹" extra="内部 CA 证书可填写指纹，连接时会核对证书；留空使用系统 CA 验证。"><Input placeholder="64 位十六进制指纹" /></Form.Item>
  </>
}
