// ISOLATED TYPECHECK SHIMS — approximate public contracts for test only.
// NOT a replacement for real BRDP library .d.ts or full monorepo build.
declare namespace JSX { interface IntrinsicElements { [elemName: string]: unknown } }
declare module 'react' {
 export function useState<T>(value:T|(()=>T)):[T,(value:T|((prev:T)=>T))=>void];
}
declare module 'react/jsx-runtime' {
 export const jsx:(type:unknown,props:unknown)=>unknown;
 export const jsxs:(type:unknown,props:unknown)=>unknown;
 export const Fragment:unknown;
}
declare module '@brdp/ui' {
 export const Content: (props:{title:string;children?:unknown})=>unknown;
 export const ErrorAlert: (props:{errorMessage?:string})=>unknown;
 export const GenerativeTable: (props:{id:string;rowKey:string;loading?:boolean;fromIndex?:number;pagination?:unknown;data:unknown[];columns:unknown[]})=>unknown;
 export const useTablePagination:()=>{currentPage:number;PAGE_SIZE:number;resetPage:()=>void;tableConfig:(n:number)=>unknown;tableFromIndex:number};
}
declare module '@brdp/ui/form' {
 export const useControlledForm:<T extends object>(v:{id:string})=>{ControlledForm:(props:{onSubmit:(v:T)=>void;onReset:()=>void;fields:({name:keyof T;type:'numeric'|'input'|'checkbox';label:string})[];submitLabel:string;resetLabel:string})=>unknown};
}
declare module '@brdp/engine' {
 export const useGet:<T>(key:readonly unknown[],url:string,options:{raw:boolean;enable:boolean;hasPagination:boolean})=>{data:{resultData?:T}|undefined;isFetching:boolean;error:unknown};
}
