import type { Locale } from './content';

export type PageKind = 'product' | 'category' | 'blog' | 'knowledge';
interface Override { kind:PageKind; entity_id:number; locale:Locale; path:string }
const base = import.meta.env.BUILD_API_BASE || 'http://127.0.0.1:8070';
let pending:Promise<void>|undefined;
const paths = new Map<string,string>();

export function getPagePaths():Promise<void> {
  if (!pending) pending = (async()=>{
    try {
      const response=await fetch(`${base}/api/public/page-paths`,{signal:AbortSignal.timeout(4000)});
      if (!response.ok) return;
      const body=await response.json();
      if (body.code!==0||!Array.isArray(body.data?.list)) return;
      for (const row of body.data.list as Override[]) paths.set(`${row.kind}:${row.entity_id}:${row.locale}`,row.path);
    } catch { /* The default routes remain usable while the API is unavailable. */ }
  })();
  return pending;
}

export function pagePath(kind:PageKind,id:number,locale:Locale,slug:string):string {
  return paths.get(`${kind}:${id}:${locale}`)||`/${locale}/${kind}/${slug}/`;
}

export function hasCustomPath(kind:PageKind,id:number,locale:Locale):boolean {
  return paths.has(`${kind}:${id}:${locale}`);
}
