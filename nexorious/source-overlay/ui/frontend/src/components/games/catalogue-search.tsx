import * as React from 'react';
import { api } from '@/api/client';
import { IGDBSearch } from '@/components/games/igdb-search';

type Candidate = {
  provider: string; external_id: string; title: string; description?: string;
  release_date?: string; artwork_url?: string; source_url?: string;
  platforms?: string[]; releases?: Array<{id:string;platform?:string;region?:string;country?:string;release_date?:string;label?:string}>;
};
type Provider = {id:string;name:string;configured:boolean};
export function CatalogueSearch({onSelect,autoFocus=false}:{onSelect:(candidate:any)=>void;autoFocus?:boolean}) {
  const [providers,setProviders]=React.useState<Provider[]>([]);
  const [provider,setProvider]=React.useState('igdb');
  const [query,setQuery]=React.useState('');
  const [results,setResults]=React.useState<Candidate[]>([]);
  const [loading,setLoading]=React.useState(false);
  const [error,setError]=React.useState('');
  React.useEffect(()=>{api.get<{providers:Provider[]}>('/games/catalogue/providers').then(r=>setProviders(r.providers)).catch(()=>setError('Could not load catalogue providers'));},[]);
  const selected=providers.find(p=>p.id===provider);
  const search=async(e:React.FormEvent)=>{e.preventDefault();if(!query.trim())return;setLoading(true);setError('');setResults([]);try{const r=await api.post<{results:Candidate[]}>('/games/catalogue/search',{provider,query:query.trim(),limit:20});setResults(r.results||[]);if(!r.results?.length)setError('No matching games found');}catch(err){setError(err instanceof Error?err.message:'Catalogue search failed');}finally{setLoading(false);}};
  return <div className="space-y-4">
    <label className="block text-sm font-medium">Catalogue source
      <select className="mt-1 block w-full rounded-md border bg-background p-2" value={provider} onChange={e=>{setProvider(e.target.value);setResults([]);setError('');}}>
        {providers.map(p=><option key={p.id} value={p.id}>{p.name}{p.id!=='igdb'&&!p.configured?' (API key required)':''}</option>)}
      </select>
    </label>
    {provider==='igdb'?<IGDBSearch onSelect={g=>onSelect({...g,provider:'igdb'})} autoFocus={autoFocus} placeholder="Search for a game to add..." showLibraryStatus/>:
      <form onSubmit={search} className="flex gap-2">
        <input autoFocus={autoFocus} className="min-w-0 flex-1 rounded-md border bg-background px-3 py-2" value={query} onChange={e=>setQuery(e.target.value)} placeholder="Search for a game..." />
        <button className="rounded-md bg-primary px-4 py-2 text-primary-foreground disabled:opacity-50" disabled={loading||!selected?.configured}>{loading?'Searching…':'Search'}</button>
      </form>}
    {provider!=='igdb'&&!selected?.configured&&<p className="text-sm text-muted-foreground">Add this provider&apos;s API key in the Nexorious Home Assistant add-on options to enable searching.</p>}
    {error&&<p className="text-sm text-destructive">{error}</p>}
    {results.map(g=><button type="button" key={g.external_id} onClick={()=>onSelect(g)} className="flex w-full items-start gap-3 rounded-lg border p-3 text-left hover:bg-muted">
      {g.artwork_url&&<img src={g.artwork_url} alt="" className="h-20 w-14 rounded object-cover"/>}
      <span className="min-w-0 flex-1"><strong className="block">{g.title}</strong><span className="text-xs text-muted-foreground">{g.platforms?.join(', ')} {g.release_date||''}</span><span className="mt-1 block text-xs text-muted-foreground">{g.releases?.map(r=>r.label||r.platform).filter(Boolean).join(' · ')}</span></span>
    </button>)}
  </div>;
}
