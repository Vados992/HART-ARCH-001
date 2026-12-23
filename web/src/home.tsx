import {ArrowUpRight,FileText,HeartPulse,HandHeart,UserRound,ShieldCheck,MessagesSquare,GraduationCap,Phone,Route,Leaf,Scale,Handshake,Plus,Lock} from "lucide-react"
import {Landscape} from "./scene"
import type {SupportCase} from "./api"

export const titles=["Головна","Мої звернення","План відновлення","Мої документи","Мій координатор","Медична підтримка","Психологічна підтримка","Соціальна допомога","Юридична допомога","Працевлаштування та навчання","Мої партнери","Мій профіль","Приватність і доступ"]
const icons=[MessagesSquare,Route,FileText,Phone,HeartPulse,Leaf,HandHeart,Scale,GraduationCap,Handshake,UserRound,ShieldCheck]
type Open=(n:number)=>void
export function Home({cases,name,go}:{cases:SupportCase[];name?:string;go:Open}){
 const active=cases.filter(x=>x.status!=="closed")
 const resolved=active.filter(x=>x.status==="resolved").length
 return <>
 <section className="welcome"><Landscape/><div>
  <h1>Вітаємо{name?", "+name:""}!</h1>
  <p>Активні звернення · {active.length}</p>
  <button onClick={()=>go(1)}><Plus size={19}/> Нове звернення</button></div>
 </section>
 {!name&&<button className="nextStep" onClick={()=>go(11)}>Заповніть профіль для доступу до планів та заявок <ArrowUpRight size={18}/></button>}
 {resolved>0&&<button className="nextStep" onClick={()=>go(1)}>Очікують вашого підтвердження · {resolved} <ArrowUpRight size={18}/></button>}
 <h2>Напрями підтримки</h2>
 <nav className="directions" aria-label="Напрями підтримки">
 {icons.map((Icon,i)=>{
  const restricted=i===4||i===5
  return <button key={i} onClick={()=>go(i+1)}><span><Icon size={28}/></span>
   {restricted?<Lock className="arrow" size={18}/>:<ArrowUpRight className="arrow" size={20}/>}
   <b>{titles[i+1]}</b>{restricted&&<small>Поки недоступно</small>}
  </button>
 })}
 </nav></>
}
export function Guidance({page,cases,go}:{page:number;cases:SupportCase[];go:Open}){
 if(page===4){
  const active=cases.filter(c=>c.assigned_to&&c.status!=="closed")
  return <section className="panel"><h2>Супровід звернень</h2>
  {!active.length?<p>Для відкритих звернень ще немає призначеного виконавця.</p>:active.map(c=><p key={c.id}><b>{c.title}</b> · Виконавця призначено. Наступний контроль {new Date(c.follow_up_at||c.due_at).toLocaleString("uk-UA")}.</p>)}
  <p>Історія та строки доступні у картці звернення. Особистий чат поки недоступний.</p>
  <button onClick={()=>go(1)}>Переглянути звернення</button></section>
 }
 if(page===5||page===6)return <section className="panel"><h2>Послуга ще не підключена</h2>
  <p>Цей розділ не приймає звернень і не має чергового фахівця. Не завантажуйте медичні документи чи психологічні записи в загальний кабінет.</p></section>
 if(page===12)return <section className="panel"><h2>Керування заявками та направленнями</h2>
  <p>У кожному розділі можна переглянути умови згоди перед поданням і відкликати активну заявку або направлення. Делегування доступу родині ще не підключено.</p>
  <div className="choices"><button onClick={()=>go(9)}>Заявки на роботу</button><button onClick={()=>go(10)}>Направлення до партнерів</button></div></section>
 return null
}
