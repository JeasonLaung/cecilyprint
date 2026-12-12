import type { MessageInstance, NoticeType } from 'antd/es/message/interface'

let messageApi: MessageInstance | null = null

export function bindAdminMessage(api: MessageInstance | null) {
  messageApi = api
}

function visibleNotices() {
  if (typeof document === 'undefined') return new Set<Element>()
  return new Set(document.querySelectorAll('.ant-message-notice'))
}

// 页面已有更具体的提示时保留页面文案；遗漏提示时由请求层自动兜底。
export function queueAdminMessage(type: Extract<NoticeType, 'success' | 'error'>, content: string) {
  const noticesBefore = visibleNotices()
  window.setTimeout(() => {
    const pageAlreadyNotified = [...visibleNotices()].some((notice) => !noticesBefore.has(notice))
    if (!pageAlreadyNotified) messageApi?.open({ type, content })
  }, 0)
}
