export function emailSnippet(value?: string) {
  if (!value) return ''
  const text = new DOMParser().parseFromString(value, 'text/html').body.textContent || ''
  return text.replace(/\s+/g, ' ').trim()
}

export function emailListTime(value?: string) {
  if (!value) return ''
  const date = new Date(value)
  return new Intl.DateTimeFormat('zh-CN', { year: date.getFullYear() === new Date().getFullYear() ? undefined : 'numeric', month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit' }).format(date)
}
