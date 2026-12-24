import {useEffect,useRef,useState} from "react"
import {BadgeCheck,Clock3,Plug,RefreshCw,ShieldCheck} from "lucide-react"
import {apiRequest, hartApi} from "./api"
import {signOut} from "./auth"

const states={pending:"Очікують перевірки",approved:"Підтверджені",declined:"Відхилені"}
const reasons={incomplete:"Бракує документів",mismatch:"Дані не збігаються",eligibility_unconfirmed:"Статус не підтверджено"}
type State=keyof typeof states
type Application={id:string;status:State;attempt:number;submitted_at:string;reason?:keyof typeof reasons;reviewed_at?:string}
type Personal=Omit<Application,"status">&{status:State|"none";challenge?:string}
type Queue={items:Application[];next:string;counts:Record<State|"overdue"|"exhausted",number>}
const date=(v:string)=>new Date(v).toLocaleString("uk-UA",{dateStyle:"short",timeStyle:"short"})
const post=(body:unknown)=>({method:"POST",body:JSON.stringify(body)})
const mine="/v1/registration"
const queue="/v1/operator/registrations"
const errorMessage=(e:unknown)=>{
 const reason=e instanceof Error?e.message.split(" ")[0]:""
 return ({
  registration_unavailable:"Приймання заявок у цій організації ще не налаштовано.",
  mfa_required:"Потрібно увійти з багатофакторною перевіркою.",
  registration_operator_mfa_required:"Потрібне підтвердження повноважень оператора та MFA.",
  registration_out_of_scope:"Для вашої організації приймання заявок не налаштовано.",
  registration_or_challenge_unavailable:"Перевірте код або оновіть чергу. Заявку могли вже розглянути.",
  identity_already_registered:"Обліковий запис уже існує. Перевірте стан доступу у вашій організації.",
  registration_changed:"Статус змінився. Оновіть сторінку.",
  invalid_access_token:"Сеанс завершився. Увійдіть повторно."
 } as Record<string,string>)[reason]||"Не вдалося виконати дію. Оновіть дані та спробуйте ще раз."
}

export function Registration({token}:{token:string}){
 const [row,setRow]=useState<Personal>()
 const [error,setError]=useState("")
 const [busy,setBusy]=useState(false)
 async function load(submit=false){
  setBusy(true);setError("")
  try{
   const data=await apiRequest<Personal>(mine,token,submit?post({previous_attempt:row?.attempt}):{})
   setRow(data)
  }catch(e){
   if(e instanceof Error&&e.message.startsWith("identity_already_registered")){
    try{await hartApi.me(token);window.location.reload();return}catch{setRow(undefined)}
   }
   setError(errorMessage(e))
  }finally{setBusy(false)}
 }
 useEffect(()=>{void load()},[token])
 return <main className="shell enrollment">
  <header className="topbar"><b className="brand">HART<span>UA</span></b><button className="secondary" onClick={()=>signOut().catch(e=>setError(errorMessage(e)))}>Вийти</button></header>
  <article className="panel">
   <ShieldCheck color="#1757bc" size={40}/><h1>Реєстрація в HART</h1>
   {error&&<p role="alert" className="error">{error}</p>}
   {row?.status==="none"&&<p>Ви увійшли через постачальника ідентифікації. Подайте заявку на доступ до кабінету ветерана. Уповноважений працівник перевірить документи особисто. Копії документів тут не потрібні.</p>}
   {row?.status==="declined"&&<><h2>Потрібна повторна перевірка</h2><p>{row.reason&&reasons[row.reason]}. Уточніть дані в оператора та надішліть запит на повторний розгляд.</p></>}
   {row?.status==="pending"&&<div aria-live="polite">
    <h2>Заявку прийнято</h2>
    <p>Під час особистої перевірки покажіть уповноваженому оператору номер заявки й код. Не надсилайте код у повідомленнях.</p>
    <div className="ticket">Заявка № {row.id.slice(0,8).toUpperCase()} · {date(row.submitted_at)}
    <strong>{row.challenge?.match(/.{1,4}/g)?.join(" ")}</strong></div>
    <p>Код діє 10 хвилин від видачі. Якщо час минув, оновіть статус, щоб отримати новий код.</p>
   </div>}
   {row&&["none","declined"].includes(row.status)&&<button disabled={busy} onClick={()=>load(true)}>{row.status==="none"?"Подати заявку":"Подати на повторний розгляд"}</button>}
   <button className="secondary" disabled={busy} onClick={()=>load()}>{busy?"Зачекайте…":"Оновити статус"}</button>
  </article>
 </main>
}

export function Operator({token}:{token:string}){
 const [filter,pick]=useState<State>("pending")
 const [data,show]=useState<Queue>()
 const [selected,select]=useState("")
 const [error,fail]=useState("")
 const [notice,notify]=useState("")
 const [busy,lock]=useState(false)
 const [sending,send]=useState(false)
 const version=useRef(0)
 async function load(status:State,after=""){
  const n=++version.current
  lock(true);fail("");pick(status)
  try{
   const d=await apiRequest<Queue>(queue+"?status="+status+"&after="+after,token)
   if(n===version.current)show(prev=>after?{...d,items:[...(prev?.items||[]),...d.items]}:d)
  }catch(e){if(n===version.current){show(undefined);fail(errorMessage(e))}}
  finally{if(n===version.current)lock(false)}
 }
 useEffect(()=>{void load("pending");return ()=>{version.current++}},[token])
 async function decide(id:string,form:HTMLFormElement){
  const input=new FormData(form)
  const status=String(input.get("status"))
  const fields=status==="approved"?{challenge:String(input.get("code")).replace(/\s/g,"")}:{reason:input.get("reason")}
  send(true);fail("");notify("")
  try{
   await apiRequest(queue+"/"+id+"/decision",token,post({status,manual_check:input.has("verified"),...fields}))
   select("");notify(status==="approved"?"Доступ надано. Рішення зареєстровано.":"Причина відмови доступна заявнику.")
   await load(filter)
  }catch(e){fail(errorMessage(e))}
  finally{send(false)}
 }
 const disabled=busy||sending
 return <section className="ops">
  <div className="sectionheading"><div><small>ПЕРЕВІРКА ДОСТУПУ</small><h1>Заявки на реєстрацію</h1></div>
   <button disabled={disabled} className="secondary" onClick={()=>{select("");notify("");void load(filter)}}><RefreshCw size={17}/> Оновити</button></div>
  <nav className="counts" aria-label="Статус заявки">{(Object.keys(states) as State[]).map(k=>
   <button key={k} aria-pressed={filter===k} disabled={disabled} onClick={()=>{select("");notify("");void load(k)}}>{states[k]}<b>{data?.counts[k]??"—"}</b></button>)}</nav>
  {data&&<p>Очікують понад 24 години · {data.counts.overdue} · Вичерпано спроби сповіщення · {data.counts.exhausted}</p>}
  {notice&&<p className="notice" role="status">{notice}</p>}
  {error&&<p className="error" role="alert">{error}</p>}
  <section className="panel" aria-busy={busy}>
   <h2>{states[filter]}</h2>
   {busy&&<p>Оновлюємо чергу…</p>}
   {!busy&&data?.items.length===0&&<p>У цій категорії немає заявок.</p>}
   {!busy&&data?.items.map(r=><article className="review" key={r.id}>
    <div className="sectionheading">
     <div><b>№ {r.id.slice(0,8).toUpperCase()}</b> · {r.attempt>1?"Повторний розгляд":"Перше звернення"}
     <small><Clock3 size={15}/> Подано {date(r.submitted_at)}{r.reviewed_at&&" · Розглянуто "+date(r.reviewed_at)}</small></div>
     {r.status==="pending"?<button className="secondary" disabled={disabled} onClick={()=>{select(selected===r.id?"":r.id);notify("");fail("")}}>{selected===r.id?"Згорнути":"Розглянути"}</button>:<span>{r.reason?reasons[r.reason]:"Доступ надано"}</span>}
    </div>
    {selected===r.id&&<Review onSubmit={form=>decide(r.id,form)} disabled={disabled}/>}
   </article>)}
   {data?.next&&<button disabled={disabled} onClick={()=>load(filter,data.next)}>Ще заявки</button>}
  </section>
 </section>
}
function Review({onSubmit,disabled}:{onSubmit:(form:HTMLFormElement)=>void;disabled:boolean}){
 const [approve,set]=useState(true)
 return <form className="decision" onSubmit={event=>{event.preventDefault();onSubmit(event.currentTarget)}}>
  <p>Звірте номер заявки на екрані заявника, документ, що посвідчує особу, та підставу для доступу. Код лише пов’язує заявку з кабінетом.</p>
  <label>Рішення<select name="status" onChange={e=>set(e.target.value==="approved")}><option value="approved">Підтвердити доступ ветерана</option><option value="declined">Відмовити</option></select></label>
  {approve?<label>Код з кабінету заявника<input name="code" autoComplete="off" maxLength={14} required pattern="[a-fA-F0-9 ]{12,14}" placeholder="12 символів"/></label>:
  <label>Причина відмови<select name="reason" required defaultValue=""><option value="" disabled>Оберіть причину</option>{Object.entries(reasons).map(([v,t])=><option key={v} value={v}>{t}</option>)}</select></label>}
  <label className="ack"><input type="checkbox" name="verified" key={String(approve)} required/> Я особисто провів або провела перевірку</label>
  <button disabled={disabled}><BadgeCheck size={18}/> {approve?"Надати доступ":"Зареєструвати відмову"}</button>
 </form>
}

const names:Record<string,string>={diia:"Дія",veteran_registry:"ЄДРВВ",esoz:"ЕСОЗ",nszu:"НСЗУ",social_registry:"Соціальні реєстри",operator_alerts:"Сповіщення операторів"}
export function Integrations({token}:{token:string}){
 const [items,set]=useState<{name:string;configured:boolean;ready:boolean}[]>()
 const [error,fail]=useState("")
 async function reload(){
  fail("");set(undefined)
  try{const response=await hartApi.connectorsStatus(token);set(response.items)}catch(e){fail(errorMessage(e))}
 }
 useEffect(()=>{void reload()},[token])
 return <section className="panel"><div className="sectionheading"><h2><Plug size={20}/> Інтеграції</h2><button disabled={!items&&!error} className="secondary" onClick={reload}>Перевірити конфігурацію</button></div>
 {error&&<p role="alert">{error}</p>}
 <div className="services">{items?.map(v=><div key={v.name}><b>{names[v.name]||v.name}</b><small>{v.ready?"Перевірено":v.configured?"Параметри задано · доступ не перевірено":"Підключення не налаштовано"}</small></div>)}</div>
 <small>Показано конфігурацію API. Тестові запити до державних систем не надсилаються.</small></section>
}
