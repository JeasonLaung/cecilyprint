// Derive a player URL without changing the link entered in the settings form.
export function youtubeEmbedURL(value: string): string | null {
  try {
    const url = new URL(value)
    if (url.protocol !== 'https:' && url.protocol !== 'http:') return null
    const host = url.hostname.toLowerCase().replace(/^www\./, '')
    const parts = url.pathname.split('/').filter(Boolean)
    let id: string | undefined
    if (host === 'youtu.be') id = parts[0]
    else if (['youtube.com', 'm.youtube.com', 'youtube-nocookie.com'].includes(host)) {
      if (url.pathname === '/watch') id = url.searchParams.get('v') || undefined
      else if (['embed', 'shorts', 'live'].includes(parts[0])) id = parts[1]
    }
    if (!id || !/^[A-Za-z0-9_-]{11}$/.test(id)) return null
    return `https://www.youtube.com/embed/${id}`
  } catch {
    return null
  }
}
