export interface Translation { locale:string; name?:string; label?:string; alt?:string; image_alt?:string; summary?:string; description?:string; meta_title?:string; meta_description?:string }
export interface Category { id:number; slug:string; image_url:string; pinned:boolean; sort_order:number; status:string; translations:Translation[] }
export interface ProductImage { id:number; url:string; sort_order:number; translations:Translation[] }
export interface AttributeValue { id:number; attribute_id:number; code:string; translations:Translation[] }
export interface Attribute { id:number; code:string; translations:Translation[]; values:AttributeValue[] }
export interface ProductAttributeValue { attribute_id:number; value_id:number; sort_order:number }
export interface Product { id:number; slug:string; sku:string; category_id:number; category?:Category; primary_image_id:number|null; images:ProductImage[]; translations:Translation[]; attribute_values:ProductAttributeValue[]; moq:number|null; unit:string; unit_price:number|null; pinned:boolean; sort_order:number; status:string }
export interface GalleryImage { url:string; alt:string }
export interface GalleryVideo { url:string; poster:string; title:string }
export interface SocialLinks { tiktok:string; facebook:string; youtube:string; linkedin:string }
export interface HomepageMetric { icon:string; translations:{locale:string;value:string;label:string}[] }
export interface SiteConfig { currency:string; default_moq:number; gallery_images_enabled:boolean; gallery_videos_enabled:boolean; gallery_images:GalleryImage[]; gallery_videos:GalleryVideo[]; social_links:SocialLinks; homepage_metrics:HomepageMetric[] }
const defaultSiteConfig:SiteConfig={currency:'USD',default_moq:20,gallery_images_enabled:false,gallery_videos_enabled:false,gallery_images:[],gallery_videos:[],homepage_metrics:[],social_links:{tiktok:'',facebook:'',youtube:'',linkedin:''}};
function socialLinks(value:unknown):SocialLinks {
 const links={...defaultSiteConfig.social_links};
 if(!value||typeof value!=='object')return links;
 for(const key of Object.keys(links) as (keyof SocialLinks)[]){
  const raw=(value as Record<string,unknown>)[key];
  if(typeof raw!=='string'||!raw.trim())continue;
  try{const url=new URL(raw.trim());if(url.protocol==='https:'||url.protocol==='http:')links[key]=url.href}catch{ /* Ignore invalid saved URLs. */ }
 }
 return links;
}
const base = import.meta.env.BUILD_API_BASE || 'http://127.0.0.1:8070';
const catalogueRequests = new Map<string, Promise<unknown[]>>();
function fetchList<T>(path:string):Promise<T[]> {
 const load=async()=>{const response=await fetch(`${base}/api/public/catalog/${path}`,{signal:AbortSignal.timeout(10000)});if(!response.ok)throw new Error(`Catalogue ${path} request failed: HTTP ${response.status}`);const body=await response.json();if(body.code!==0||!Array.isArray(body.data?.list))throw new Error(`Catalogue ${path} response is invalid`);return body.data.list as T[];};
 if(import.meta.env.DEV)return load();
 if(!catalogueRequests.has(path)){
  const request=load().catch(error=>{catalogueRequests.delete(path);throw error;});
  catalogueRequests.set(path,request);
 }
 return catalogueRequests.get(path) as Promise<T[]>;
}
export const getCategories = () => fetchList<Category>('categories');
export const getProducts = () => fetchList<Product>('products');
let footerCategoriesRequest: Promise<Category[]> | undefined;
function loadFooterCategories(): Promise<Category[]> {
 return Promise.all([getCategories(),getProducts()]).then(([categories,products])=>{
  const counts=new Map<number,number>();
  for(const product of products) counts.set(product.category_id,(counts.get(product.category_id)||0)+1);
  return categories.filter(category=>counts.has(category.id))
   .sort((a,b)=>(counts.get(b.id)||0)-(counts.get(a.id)||0)||a.id-b.id).slice(0,4);
 });
}
export function getFooterCategories(): Promise<Category[]> {
 if (import.meta.env.DEV) return loadFooterCategories();
 return footerCategoriesRequest ??= loadFooterCategories();
}
export const getAttributes = () => fetchList<Attribute>('attributes');
export interface Salesperson { name:string; position:string; phone:string; whatsapp:string; email:string; address:string; avatar:string; languages:string[] }
let defaultSalespersonRequest:Promise<Salesperson|null>|undefined;
let defaultSalespersonExpires=0;
export async function getDefaultSalesperson():Promise<Salesperson|null> {
 if(!defaultSalespersonRequest||Date.now()>=defaultSalespersonExpires){
  defaultSalespersonExpires=Date.now()+30_000;
  defaultSalespersonRequest=(async()=>{try{const response=await fetch(`${base}/api/public/default-salesperson`,{signal:AbortSignal.timeout(10000)});if(!response.ok)return null;const body=await response.json();return body.code===0&&body.data?.name?body.data:null}catch{return null}})();
 }
 return defaultSalespersonRequest;
}
let siteConfigRequest:Promise<SiteConfig>|undefined;
let siteConfigExpires=0;
export async function getSiteConfig(required=false):Promise<SiteConfig> {
 try {
  if(!siteConfigRequest||Date.now()>=siteConfigExpires){
   siteConfigExpires=Date.now()+30_000;
   siteConfigRequest=(async()=>{const response=await fetch(`${base}/api/public/site`,{signal:AbortSignal.timeout(4000)});if(!response.ok)throw new Error('site settings unavailable');const body=await response.json();if(body.code!==0||!body.data?.default_currency||!body.data?.default_moq)throw new Error('site currency or MOQ missing');return {currency:body.data.default_currency,default_moq:body.data.default_moq,gallery_images_enabled:body.data.gallery_images_enabled===true,gallery_videos_enabled:body.data.gallery_videos_enabled===true,gallery_images:Array.isArray(body.data.gallery_images)?body.data.gallery_images:[],gallery_videos:Array.isArray(body.data.gallery_videos)?body.data.gallery_videos:[],homepage_metrics:Array.isArray(body.data.homepage_metrics)?body.data.homepage_metrics:[],social_links:socialLinks(body.data.social_links)}})();
  }
  return await siteConfigRequest;
 }catch(error){siteConfigRequest=undefined;if(required)throw error;return {...defaultSiteConfig}}
}
export function translated(rows:Translation[]|undefined,locale:'en'|'es',field:keyof Translation='name'):string {return rows?.find(t=>t.locale===locale)?.[field]||rows?.find(t=>t.locale==='en')?.[field]||''}
export function name(value:{translations:Translation[]},locale:'en'|'es') {return translated(value.translations,locale,'name')}
export function primaryImage(product:Product) {return product.images?.find(image=>image.id===product.primary_image_id)}
export function imageURL(value:string) {return value.startsWith('local://') ? `/static/files/${value.slice(8)}` : value }
export function price(value:number,locale:'en'|'es',currency:string) {return new Intl.NumberFormat(locale==='es'?'es-ES':'en-GB',{style:'currency',currency}).format(value)}

let navigationCategoriesRequest: Promise<Category[]> | undefined;
export function getNavigationCategories(): Promise<Category[]> {
 if (!navigationCategoriesRequest) navigationCategoriesRequest = Promise.all([getCategories(), getProducts()]).then(([categories,products])=>categories.filter(category=>products.some(product=>product.category_id===category.id)));
 return navigationCategoriesRequest;
}
