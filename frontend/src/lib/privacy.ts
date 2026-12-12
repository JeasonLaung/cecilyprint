export const privacyStorageKey = 'starpleats.privacy.v1';
export const privacyChangeEvent = 'starpleats:privacy-change';
export const privacyOpenEvent = 'starpleats:privacy-open';

export function allowsExternalMedia(): boolean {
 try {
  const preference = JSON.parse(localStorage.getItem(privacyStorageKey) || 'null');
  return preference?.version === 1 && preference.externalMedia === true;
 } catch { return false; }
}

// Editorial HTML is sanitized by the backend. Defer embeds before the browser
// parses the document so third-party requests cannot precede a visitor's choice.
export function deferExternalFrames(html: string): string {
 return html.replace(/<iframe\b[^>]*>/gi, tag => tag.replace(/\ssrc\s*=/i, ' data-privacy-src='));
}

export function hasPrivacyPreference(): boolean {
 try {
  const preference=JSON.parse(localStorage.getItem(privacyStorageKey)||'null');
  return preference?.version===1 && typeof preference.externalMedia==='boolean';
 } catch {return false;}
}
