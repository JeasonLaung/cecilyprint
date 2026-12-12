import client, { type PageResult } from './client'
import type { I18nLanguage } from './system'
export interface Translation { locale:string; name?:string; description?:string; summary?:string; meta_title?:string; meta_description?:string; image_alt?:string; label?:string; alt?:string }
export interface Category { id:number; slug:string; parent_id:number|null; image_url:string; pinned:boolean; sort_order:number; status:string; translations:Translation[] }
export interface ProductImage { id?:number; url:string; sort_order:number; translations:Translation[] }
export interface AttributeValue { id:number; attribute_id:number; code:string; sort_order:number; translations:Translation[] }
export interface Attribute { id:number; category_id:number|null; code:string; sort_order:number; status:string; translations:Translation[]; values:AttributeValue[] }
export interface ProductAttributeValue { attribute_id:number; value_id:number; sort_order:number }
export interface Product { id:number; category_id:number; category?:Category; slug:string; sku:string; primary_image_id:number|null; primary_image_index?:number|null; images:ProductImage[]; translations:Translation[]; attribute_values:ProductAttributeValue[]; moq:number|null; unit:string; unit_price:number|null; pinned:boolean; sort_order:number; status:string }
export interface CatalogListParams { q?:string; status?:string; pinned?:boolean; category_id?:number|'global'; sort_by?:string; sort_order?:'asc'|'desc'; page?:number; size?:number }
export type CatalogListKind = 'categories'|'products'|'attributes'
export const updateCatalogListField = async (kind:CatalogListKind,id:number,value:{status?:string;sort_order?:number}) =>
  (await client.patch(`/catalog/${kind}/${id}/list-field`,value)).data
const pendingLists = new Map<string,Promise<unknown>>()
function catalogList<T>(kind:CatalogListKind,params?:CatalogListParams):Promise<T[]> {
  const key = `${kind}:${JSON.stringify(params ?? {})}`
  const pending = pendingLists.get(key) as Promise<T[]>|undefined
  if (pending) return pending
  const request = client.get<{data:{list:T[]}}>(`/catalog/${kind}`,{params})
    .then(response => response.data.data.list)
    .finally(() => pendingLists.delete(key))
  pendingLists.set(key,request)
  return request
}
const catalogPage = async <T>(kind:CatalogListKind,params:CatalogListParams):Promise<PageResult<T>> =>
  (await client.get<{data:PageResult<T>}>(`/catalog/${kind}`,{params})).data.data
export const translated = (rows:Translation[]|undefined,locale:string,field:keyof Translation='name') => rows?.find(x=>x.locale===locale)?.[field] || rows?.find(x=>x.locale==='en')?.[field] || ''
export const primaryImage = (product:Product) => product.images?.find(x=>x.id===product.primary_image_id)
export const categories = (params?:CatalogListParams) => catalogList<Category>('categories',params)
export const categoryPage = (params:CatalogListParams) => catalogPage<Category>('categories',params)
export const saveCategory = async (value:Partial<Category>) => (await client.request({url:`/catalog/categories${value.id ? `/${value.id}` : ''}`,method:value.id?'put':'post',data:value})).data
export const deleteCategory = async (id:number) => (await client.delete(`/catalog/categories/${id}`)).data
export const products = (params?:CatalogListParams) => catalogList<Product>('products',params)
export const productPage = (params:CatalogListParams) => catalogPage<Product>('products',params)
export const product = async (id:number) => (await client.get<{data:Product}>(`/catalog/products/${id}`)).data.data
export const saveProduct = async (value:Partial<Product>) => (await client.request<{data:Product}>({url:`/catalog/products${value.id ? `/${value.id}` : ''}`,method:value.id?'put':'post',data:value})).data.data
export const deleteProduct = async (id:number) => (await client.delete(`/catalog/products/${id}`)).data
export const attributes = (params?:CatalogListParams) => catalogList<Attribute>('attributes',params)
export const attributePage = (params:CatalogListParams) => catalogPage<Attribute>('attributes',params)
export const saveAttribute = async (value:Partial<Attribute>) => (await client.request<{data:Attribute}>({url:`/catalog/attributes${value.id ? `/${value.id}` : ''}`,method:value.id?'put':'post',data:value})).data.data
export const deleteAttribute = async (id:number) => (await client.delete(`/catalog/attributes/${id}`)).data
export const enabledCatalogLanguages = async (): Promise<I18nLanguage[]> => {
  const response = await client.get<{data:{languages:I18nLanguage[]}}>('/public/i18n')
  const languages = response.data.data.languages.filter(language => language.enabled && /^[a-z]{2}$/.test(language.code)).sort((a,b) => a.sort_order-b.sort_order)
  if (!languages.some(language => language.code === 'en')) throw new Error('请先在国际化设置中启用英文 en')
  return languages
}
