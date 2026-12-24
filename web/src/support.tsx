import {useEffect,useState} from "react"
import {CalendarDays,Search,RefreshCw} from "lucide-react"
import {apiRequest,PartnerOrganization} from "./api"

const categories:Record<string,string>={medical:"Медицина",psychological:"Психологічна підтримка",rehabilitation:"Реабілітація",education:"Навчання",employment:"Робота",housing:"Житло",legal:"Право",social:"Соціальна допомога",benefits:"Пільги"}
const states:Record<string,string>={requested:"Очікує підтвердження",confirmed:"Підтверджено",withdrawn:"Відкликано",declined:"Відмовлено",completed:"Завершено",cancelled:"Скасовано"}
type Visit={id:string;status:string;format:string;starts_at:string}
export function SearchServices({token}:{token:string}){
 const [items,set]=useState<PartnerOrganization[]>(),[busy,wait]=useState(false),[error,fail]=useState(false)
 return <section className="panel support">
  <h2><Search size={22}/> HART AI · Довідник послуг</h2>
  <p>Пошук за назвою та напрямом серед перевірених організацій. Не вводьте особисті дані.</p>
  <form className="supportGrid" onSubmit={async e=>{
   e.preventDefault()
   const data=Object.fromEntries(new FormData(e.currentTarget))
   wait(true);fail(false);set(undefined)
   try{set((await apiRequest<{items:PartnerOrganization[]}>("/v1/ai/navigation",token,{method:"POST",body:JSON.stringify(data)})).items)}
   catch{fail(true)}finally{wait(false)}
  }}>
   <label>Організація<input name="name" maxLength={80} placeholder="Частина назви"/></label>
   <label>Напрям<select name="service_type"><option value="">Усі послуги</option>{Object.entries(categories).map(([v,n])=><option key={v} value={v}>{n}</option>)}</select></label>
   <button disabled={busy}>Знайти послуги</button>
  </form>
  <div role="status">{error?"Довідник недоступний":items?.length===0?"Збігів немає":items?.length===100?"Перші 100 збігів. Уточніть пошук.":""}</div>
  {items?.map(o=><div className="record" key={o.id}><b>{o.name}</b><span>{o.service_types.map(v=>categories[v]||v).join(" · ")}</span></div>)}
 </section>
}

export function Visits({token,zone,staff=false}:{token:string;zone:string;staff?:boolean}){
 const path="/v1/"+zone+"/visits"+(staff?"/assigned":"")
 const [list,set]=useState<{items:Visit[],more:boolean}>(),[busy,wait]=useState(false),[message,notify]=useState("")
 const [epoch,reset]=useState(0),[offset,move]=useState(0)
 async function refresh(id?:string,data?:unknown,start=0){
  wait(true);notify("")
  try{
   if(data)await apiRequest(path+(id?"/"+id:""),token,{method:id?"PATCH":"POST",body:JSON.stringify(data)})
   const next=await apiRequest<{items:Visit[],more:boolean}>(path+"?offset="+start,token)
   set(next);move(start);reset(v=>v+1)
  }catch(e){
   const code=e instanceof Error?e.message.split(" ")[0]:""
   const messages:Record<string,string>={care_sandbox_disabled:"Тестовий запис для цієї організації вимкнено.",visit_access_denied:"Перевірте права доступу та багатофакторний вхід.",visit_conflict:"Цей час недоступний або статус заявки змінився. Оновіть записи.",no_active_specialist:"Для обраного часу немає призначеного фахівця. Зверніться до координатора.",invalid_visit:"Оберіть майбутній час у межах 90 днів, на початку години за UTC."}
   notify(messages[code]||"Не вдалося підтвердити дію. Оновіть записи.")
   if(!data||code==="visit_access_denied"||code==="invalid_access_token")set(undefined)
  }finally{wait(false)}
 }
 useEffect(()=>{void refresh()},[path,token])
 const active=list?.items.some(v=>["requested","confirmed"].includes(v.status))
 return <section className="panel support">
  <div className="sectionheading"><h2><CalendarDays size={23}/> {staff?(zone==="clinical"?"Записи до лікаря":"Записи до психолога"):"Запис до фахівця"}</h2>
   <button className="secondary" disabled={busy} onClick={()=>refresh()}><RefreshCw size={17}/> Оновити</button></div>
  <p>Лише тестові записи. Цей розділ не надає невідкладної допомоги.</p>
  {message&&<p role="alert">{message}</p>}
  {list&&!staff&&!active&&!offset&&<form key={epoch} className="supportGrid" onSubmit={e=>{
   e.preventDefault()
   const f=new FormData(e.currentTarget)
   const starts=new Date(String(f.get("day"))+"T"+String(f.get("hour"))+":00:00Z")
   if(!Number.isFinite(starts.getTime()))return
   void refresh("",{starts_at:starts.toISOString(),format:f.get("format"),consent:"visit-v1"})
  }}>
   <label>Дата за UTC<input type="date" name="day" required/></label>
   <label>Час за UTC<select name="hour" defaultValue="10">{Array.from({length:24},(_,n)=>String(n).padStart(2,"0")).map(h=><option key={h} value={h}>{h}:00</option>)}</select></label>
   <label>Формат<select name="format"><option value="remote">Онлайн</option><option value="onsite">Очно</option></select></label>
   <label className="accept"><input type="checkbox" required/> Дозволяю передати час і формат зустрічі призначеному фахівцю. До завершення зустрічі заявку можна відкликати.</label>
   <button disabled={busy}>Запросити зустріч</button>
  </form>}
  {offset>0&&<button disabled={busy} onClick={()=>refresh(undefined,undefined,offset-100)}>Попередні записи</button>}
  {list?.more&&<button disabled={busy} onClick={()=>refresh(undefined,undefined,offset+100)}>Наступні записи</button>}
  {list?.items.length===0&&<p>Записів ще немає.</p>}
  {list?.items.map(v=>{
   const future=Date.parse(v.starts_at)>Date.now()
   const actions:Record<string,string>=staff?
    (v.status==="requested"?{...(future?{confirmed:"Підтвердити"}:{}),declined:"Відмовити"}:v.status==="confirmed"?{...(!future?{completed:"Завершити"}:{}),cancelled:"Скасувати"}:{}):
    ["requested","confirmed"].includes(v.status)?{withdrawn:"Відкликати"}:{}
   return <article className="record" key={v.id}><div>
    <b>{states[v.status]}</b><p>{new Date(v.starts_at).toLocaleString("uk-UA",{dateStyle:"medium",timeStyle:"short"})} · місцевий час · {v.format==="remote"?"Онлайн":"Очно"}</p><small>№ {v.id.slice(0,8)}</small></div>
    {Object.entries(actions).map(([status,text])=><button key={status} className={status==="confirmed"?"":"secondary"} disabled={busy} onClick={()=>refresh(v.id,{status})}>{text}</button>)}
   </article>
  })}
 </section>
}
