import { useEffect, useRef, useState } from 'react'
import { Drawer, Space, Tag, Typography } from 'antd'
import { LoadingOutlined } from '@ant-design/icons'
import { streamBuildLogs } from '../api/build'

interface Props {
  open: boolean
  version: string
  onClose: () => void
  onFinished?: () => void
}

export default function BuildLogDrawer({ open, version, onClose, onFinished }: Props) {
  const [session, setSession] = useState<{
    version: string
    lines: string[]
    state: 'streaming' | 'finished' | 'error'
    error: string
  }>({ version: '', lines: [], state: 'streaming', error: '' })
  const boxRef = useRef<HTMLDivElement>(null)
  const current = session.version === version
    ? session
    : { version, lines: [], state: 'streaming' as const, error: '' }

  useEffect(() => {
    if (!open || !version) return
    const controller = new AbortController()
    void streamBuildLogs(version, controller.signal, (line) => {
      setSession((previous) => ({
        version,
        lines: previous.version === version ? [...previous.lines, line] : [line],
        state: 'streaming',
        error: '',
      }))
    }).then(() => {
      setSession((previous) => ({
        version,
        lines: previous.version === version ? previous.lines : [],
        state: 'finished',
        error: '',
      }))
      onFinished?.()
    }).catch((reason: unknown) => {
      if ((reason as Error).name === 'AbortError') return
      setSession((previous) => ({
        version,
        lines: previous.version === version ? previous.lines : [],
        state: 'error',
        error: (reason as Error).message,
      }))
    })
    return () => controller.abort()
  }, [open, version, onFinished])

  useEffect(() => {
    if (boxRef.current) boxRef.current.scrollTop = boxRef.current.scrollHeight
  }, [current.lines])

  const status = current.state === 'finished'
    ? <Tag color="success">输出完成</Tag>
    : current.state === 'error'
      ? <Tag color="error">连接失败</Tag>
      : <Tag icon={<LoadingOutlined spin />} color="processing">实时输出</Tag>

  return (
    <Drawer
      title={<Space><span>构建日志：{version}</span>{status}</Space>}
      open={open}
      onClose={onClose}
      width={720}
    >
      {current.error && <Typography.Paragraph type="danger">{current.error}</Typography.Paragraph>}
      <div
        ref={boxRef}
        style={{
          background: '#0d1117', color: '#7ee787', padding: 16, borderRadius: 8,
          fontFamily: 'Menlo, Monaco, Consolas, monospace', fontSize: 12, lineHeight: 1.6,
          minHeight: 480, maxHeight: 'calc(100vh - 180px)', overflow: 'auto', whiteSpace: 'pre-wrap',
        }}
      >
        {current.lines.length === 0
          ? <span style={{ color: '#8b949e' }}>(正在等待服务器输出...)</span>
          : current.lines.map((line, index) => <div key={`${index}-${line}`}>{line}</div>)}
      </div>
    </Drawer>
  )
}
