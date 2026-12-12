type OriginalEmail = {
  fromName?: string
  fromEmail?: string
  to: string
  date: string
  subject: string
  html?: string
  text?: string
}

function escapeHtml(value: string) {
  return value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] || character)
}

function originalDate(value: string) {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : new Intl.DateTimeFormat('en-GB', { dateStyle: 'medium', timeStyle: 'short' }).format(date)
}

export function quotedEmailBody(email: OriginalEmail) {
  const senderName = email.fromName?.trim() || email.fromEmail?.trim() || 'Starpleats'
  const sender = email.fromEmail && senderName !== email.fromEmail
    ? `${escapeHtml(senderName)} &lt;${escapeHtml(email.fromEmail)}&gt;`
    : escapeHtml(senderName)
  const originalBody = email.html || `<div style="white-space:pre-wrap">${escapeHtml(email.text || '')}</div>`

  return `<p><br></p><div style="margin-top:24px;padding-top:16px;border-top:1px solid #d9dfe7;">` +
    `<p style="margin:0 0 10px;color:#667085;font-size:12px;">Original message</p>` +
    `<div style="padding:12px;background:#f2f4f7;border-radius:6px;line-height:1.7;font-size:13px;">` +
    `<div>From: ${sender}</div><div>Date: ${escapeHtml(originalDate(email.date))}</div>` +
    `<div>To: ${escapeHtml(email.to)}</div><div>Subject: ${escapeHtml(email.subject)}</div></div>` +
    `<div style="padding:16px 0;">${originalBody}</div></div>`
}

export function prefixedSubject(subject: string, prefix: 'Re' | 'Fwd') {
  return new RegExp(`^${prefix}:`, 'i').test(subject.trim()) ? subject : `${prefix}: ${subject}`
}
