import React,{useState} from "react"
import {Alert,Button,Platform,Switch,Text,TextInput,View} from "react-native"
import * as Device from "expo-device"
import * as Notifications from "expo-notifications"
import Constants from "expo-constants"
import {request} from "./api"

Notifications.setNotificationHandler({handleNotification:async()=>({shouldShowAlert:true,shouldPlaySound:false,shouldSetBadge:false})})
export async function unbind(token:string){await request("/v1/phone",token,{method:"DELETE"})}
export function Phone({token}:{token:string}){
 const [busy,setBusy]=useState(false)
 async function change(on:boolean){
  setBusy(true)
  try{
   if(on){
    const projectId=Constants.easConfig?.projectId||process.env.EXPO_PUBLIC_EAS_PROJECT_ID
    if(!Device.isDevice||!projectId)throw Error()
    if(Platform.OS==="android")await Notifications.setNotificationChannelAsync("updates",{name:"Оновлення",importance:Notifications.AndroidImportance.DEFAULT})
    if(!(await Notifications.requestPermissionsAsync()).granted)throw Error()
    const push=await Notifications.getExpoPushTokenAsync({projectId})
    await request("/v1/phone",token,{method:"PUT",body:JSON.stringify({token:push.data,consent:true})})
   }else await unbind(token)
   Alert.alert("HART",on?"Телефон зареєстровано для сповіщень.":"Телефон від’єднано.")
  }catch{Alert.alert("HART","Зміну не підтверджено. Перевірте дозволи, підключення та налаштування застосунку.")}
  finally{setBusy(false)}
 }
 return <View style={{gap:10}}>
  <Text>На екрані може з’явитися назва HART. Через Expo передаються ідентифікатор пристрою та загальне повідомлення про оновлення. Новий телефон замінює попередній.</Text>
  <Button disabled={busy} title="Погоджуюсь і вмикаю сповіщення" onPress={()=>change(true)}/>
  <Button disabled={busy} title="Вимкнути сповіщення" onPress={()=>change(false)}/>
 </View>
}
type Visit={id:string;status:string;starts_at:string;format:string}
const label:Record<string,string>={requested:"Очікує",confirmed:"Підтверджено",cancelled:"Скасовано",withdrawn:"Відкликано",completed:"Завершено",declined:"Відмовлено"}
export function Visits({token,zone}:{token:string;zone:string}){
 const path="/v1/"+zone+"/visits"
 const [items,setItems]=useState<Visit[]>([])
 const [busy,setBusy]=useState(false)
 const [consent,setConsent]=useState(false)
 const [date,setDate]=useState("")
 const [remote,setRemote]=useState(true)
 const [message,setMessage]=useState("")
 async function reload(id?:string){
  setBusy(true);setMessage("")
  try{
   if(id==="create"){
    const d=new Date(date.replace(" ","T")+":00")
    if(!consent||!Number.isFinite(d.getTime())||d<=new Date()||d.getUTCMinutes()!==0)throw Error()
    await request(path,token,{method:"POST",body:JSON.stringify({format:remote?"remote":"onsite",consent:"visit-v1",starts_at:d.toISOString()})})
    setConsent(false)
   }else if(id)await request(path+"/"+id,token,{method:"PATCH",body:JSON.stringify({status:"withdrawn"})})
   setItems((await request<{items:Visit[]}>(path,token)).items)
  }catch{setItems([]);setMessage("Перевірте час, доступ із MFA та призначення фахівця. Оновіть дані.")}
  finally{setBusy(false)}
 }
 const [open,show]=useState(false)
 return <View style={{gap:10}}>
  <Button title={zone==="clinical"?"Медична підтримка":"Психологічна підтримка"} onPress={()=>{if(!open)void reload();show(!open)}}/>
  {open&&<>
   <Text>Тестові записи. Цей розділ не надає невідкладної допомоги.</Text>
   <TextInput style={{padding:12,borderWidth:1,borderRadius:8}} placeholder="РРРР-ММ-ДД ГГ:00" value={date} onChangeText={setDate}/>
   <Text>Місцевий час, до 90 днів. {remote?"Онлайн":"Очно"}</Text>
   <Switch accessibilityLabel="Онлайн" value={remote} onValueChange={setRemote}/>
   <Text>Дозволяю передати час і формат зустрічі призначеному фахівцю.</Text>
   <Switch accessibilityLabel="Згода на запис" value={consent} onValueChange={setConsent}/>
   <Button disabled={busy||!consent} title="Запросити зустріч" onPress={()=>reload("create")}/>
   <Button disabled={busy} title="Оновити записи" onPress={()=>reload()}/>
   {message&&<Text>{message}</Text>}
   {items.map(v=><View key={v.id}><Text>{new Date(v.starts_at).toLocaleString()} · {label[v.status]}</Text>
    {["requested","confirmed"].includes(v.status)&&<Button disabled={busy} title="Відкликати" onPress={()=>reload(v.id)}/>}</View>)}
  </>}
 </View>
}
export function Directory({token}:{token:string}){
 const [term,search]=useState(""), [result,display]=useState("")
 async function find(){
  try{
   const data=await request<{items:{name:string}[]}>("/v1/ai/navigation",token,{method:"POST",body:JSON.stringify({name:term})})
   display(data.items.map(x=>x.name).join("\n")||"Збігів немає")
  }catch{display("Довідник недоступний")}
 }
 return <View style={{gap:8}}><Text>HART AI · Перевірені послуги</Text><TextInput value={term} onChangeText={search} maxLength={80} placeholder="Назва організації" style={{padding:12,borderWidth:1,borderRadius:8}}/><Button title="Знайти" onPress={find}/><Text>{result}</Text></View>
}
