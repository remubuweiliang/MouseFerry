"use strict"

const $ = id => document.getElementById(id)
const all = selector => Array.from(document.querySelectorAll(selector))
const show = (id, yes) => { $(id).hidden = !yes }
const text = (id, value) => { if ($(id).textContent !== value) $(id).textContent = value }
const dialog = $("dialog")
let current, draft, dragging, sliding, view, devicesKey, modal, ticket, toastTimeout
let selected=0, zoom=1, pan={x:0,y:0}, activePeer, editingGuard=false
let lastResponse = ""
let labels = languages.en
const t = (key, seconds) => (labels[key] ?? languages.en[key]).replace("{seconds}", String(seconds ?? 0))

const languageButton=$("language"), languageMenu=$("languageMenu")
for(const [code, dict] of Object.entries(languages)){
  const item=document.createElement("button")
  item.setAttribute("role","menuitemradio")
  item.tabIndex=-1
  item.lang=item.value=code
  item.textContent=dict.languageName
  languageMenu.append(item)
}
const languageItems=Array.from(languageMenu.children)
function toggleLanguage(open, focus=false){
  languageMenu.hidden=!open
  languageButton.setAttribute("aria-expanded", String(open))
  if(open)languageItems.find(b=>b.getAttribute("aria-checked")==="true")?.focus()
  else if(focus)languageButton.focus()
}
languageButton.onclick=()=>toggleLanguage(languageMenu.hidden)
languageButton.onkeydown=e=>{
  if(e.key==="ArrowDown"||e.key==="ArrowUp"){
    e.preventDefault()
    toggleLanguage(true)
  }
}
languageMenu.onclick=e=>{
  const item=e.target.closest("button")
  if(!item)return
  toggleLanguage(false,true)
  send("language",{language:item.value})
}
languageMenu.onkeydown=e=>{
  if(e.key==="Tab")return toggleLanguage(false,true)
  const i=languageItems.indexOf(document.activeElement), n=languageItems.length
  const next={ArrowDown:(i+1)%n,ArrowUp:(i+n-1)%n,Home:0,End:n-1}[e.key]
  if(e.key==="Escape")toggleLanguage(false,true)
  else if(next!==undefined)languageItems[next].focus()
  else return
  e.preventDefault()
}
function dismissLanguage(e){
  if(!languageMenu.hidden&&!languageButton.parentElement.contains(e.target))toggleLanguage(false)
}
document.addEventListener("pointerdown",dismissLanguage)
document.addEventListener("focusin",dismissLanguage)
window.addEventListener("blur",()=>toggleLanguage(false))

function renderLanguage(v) {
  if (current?.locale === v.locale && current?.language === v.language) return
  labels = languages[v.locale] || languages.en
  const name=languages[v.language]?.languageName || t("system")
  text("languageName",name)
  languageButton.setAttribute("aria-label",t("language")+" · "+name)
  for(const item of languageItems)item.setAttribute("aria-checked",String(item.value===(v.language||"")))
  document.documentElement.lang = v.locale
  all("[data-i18n]").forEach(el => { el.textContent = t(el.dataset.i18n) })
  for (const [key, attr] of [["label","aria-label"],["tip","title"],["placeholder","placeholder"]]) {
    all("[data-"+key+"]").forEach(el => el.setAttribute(attr, t(el.dataset[key])))
  }
  devicesKey = null
  show("toast", false)

}

function post(raw) {
  if (window.webkit?.messageHandlers?.mouseferry) window.webkit.messageHandlers.mouseferry.postMessage(raw)
  else if (window.chrome?.webview) window.chrome.webview.postMessage(raw)
}
function send(op, data={}) { post(JSON.stringify({op, ...data})) }
function toast(value) {
  const el = $("toast")
  clearTimeout(toastTimeout)
  ;(dialog.open ? dialog : document.body).appendChild(el)
  text("toast",value)
  show("toast",true)
  toastTimeout=setTimeout(()=>show("toast",false),3200)
}

function setModal(type,title) {
  toggleLanguage(false)
  text("dialogTitle",title)
  if(modal===type&&dialog.open)return
  modal=type
  for(const id of ["help","manage","forgetDialog","resetDialog","keyboardDialog","healthDialog","tuning","discover","pairDialog"]){
    show(id,id===type||(type==="pair"&&id==="pairDialog"))
  }
  if(!dialog.open)dialog.showModal()
}
function closeDialog(cancel=true) {
  if(modal==="pair"&&cancel)send("cancel")
  if(dialog.open)dialog.close()
  editingGuard=false
  modal=null
  ticket=null
  $("code").value=""
  show("toast",false)
}
dialog.addEventListener("cancel",e=>{e.preventDefault();closeDialog()})
all("[data-action]").forEach(el=>el.onclick=()=>{
  if(el.dataset.action==="help")setModal("help",t("help"))
  else closeDialog()
})
function forgetPeer(peer){
  activePeer=peer
  setModal("forgetDialog",t("forgetTitle"))
  text("forgetName",peer.device.name)
}
$("forget").onclick=()=>forgetPeer(activePeer)
$("leave").onclick=()=>forgetPeer(current.peers[0])
$("confirmForget").onclick=()=>{closeDialog();send("forget",{slot:activePeer.slot})}
$("grant").onclick=()=>post("permission")
$("network").onclick=()=>post("network")
$("quit").onclick=()=>post("quit")
$("pause").onclick=()=>send(current.paused?"resume":"pause")
$("connection").onclick=()=>{
  setModal("healthDialog",t("health"))
  renderHealth(current)
}
$("healthPeer").onchange=()=>renderHealth(current)
$("arm").onclick=()=>send(current.pairing?"cancel":"open")
$("invite").onclick=()=>{
  setModal("discover",t("invite"))
  renderNearby(current.devices)
  send("refresh")
}
$("refresh").onclick=()=>{
  $("refresh").classList.add("spin")
  setTimeout(()=>$("refresh").classList.remove("spin"),650)
  send("refresh")
}
$("manual").onsubmit=e=>{
  e.preventDefault()
  const ip=$("ip").value.trim()
  if(!ip){$("ip").focus();return}
  send("join",{ip})
}
$("reconnect").onsubmit=e=>{
  e.preventDefault()
  const ip=$("newIP").value.trim()
  if(ip){closeDialog();send("reconnect",{ip,slot:activePeer.slot})}
  else $("newIP").focus()
}
$("code").oninput=()=>{
  const digits=$("code").value.replace(/[^0-9]/g,"").slice(0,8)
  $("code").value=digits.replace(/^(\d{4})(\d+)/,"$1 $2")
}
$("verify").onsubmit=e=>{
  e.preventDefault()
  const code=$("code").value.replace(/ /g,"")
  if(code.length!==8){toast(t("enterEight"));return}
  send("verify",{ticket,code})
}
$("approve").onclick=()=>send("approve",{ticket})

function renderPair(v) {
  if(!v.stage){
    if(modal==="pair")closeDialog(false)
    return
  }
  const entering=v.stage==="enter"
  const fresh=ticket!==v.ticket || current?.stage!==v.stage
  setModal("pair", t("pair_" + v.stage))
  text("instructions", t("detail_" + v.stage))
  text("candidate",[v.candidate,v.candidate_ip].filter(Boolean).join("   ·   "))
  ticket=v.ticket
  show("consent",v.stage==="show"||v.stage==="approve"||v.stage==="enter")
  show("digits",!!v.code)
  text("digits",v.code?v.code.slice(0,4)+" "+v.code.slice(4):"")
  show("verify",entering)
  show("approve",v.stage==="approve")
  show("time", !!v.seconds)
  text("time", t("countdown", v.seconds))
  if(entering && fresh){$("code").value="";$("code").focus()}
  if(entering && v.error)$("code").select()
}

function renderNearby(devices) {
  const key=JSON.stringify(devices)
  if(key===devicesKey)return
  devicesKey=key
  const list=$("nearby")
  list.replaceChildren()
  if(!devices.length){
    list.innerHTML='<div class="searching"><svg class="icon"><use href="#i-wifi"/></svg><span></span></div>'
    list.querySelector("span").textContent=t("searching")
    return
  }
  for(const d of devices){
    const item=document.createElement("button")
    item.className="found"
    item.innerHTML="<span><strong></strong><small></small></span><span></span>"
    item.lastElementChild.textContent=t("pairAction")
    item.querySelector("strong").textContent=d.name
    item.querySelector("small").textContent=[d.platform,d.ip].filter(Boolean).join(" · ")
    item.onclick=()=>send("join",{ip:d.ip,id:d.id})
    list.append(item)
  }
}

const colors=[
 ["#325edb","#e4ecff","#599bff","#2446c7"],["#b9521a","#ffeddc","#ffac62","#dd582b"],
 ["#0c816f","#d8f4ef","#47c8bd","#086c72"],["#794dcc","#efe6ff","#ac8ffd","#6446bd"],
 ["#b33167","#ffe6ee","#fb87a8","#bc2b60"],["#147799","#dff3ff","#61bae5","#106191"],
 ["#8a6312","#fff0c9","#ecbc4a","#a96c19"],["#51617d","#e5ebf6","#8398b8","#364963"]
]
function theme(el,slot){
  const c=colors[slot-1]||colors[0]
  for(const [i,k] of ["accent","tint","sky","deep"].entries())el.style.setProperty("--"+k,c[i])
}
function nodeFor(slot){return current.desk.nodes.find(n=>n.slot===slot)}
function nameFor(i){
  const entry=current.desk.tiles[i]
  const siblings=current.desk.tiles.filter(q=>q.slot===entry.slot)
  return nodeFor(entry.slot).name+(siblings.length>1?" · "+(siblings.indexOf(entry)+1):"")
}
function renderHistory(samples,empty){
  const good=samples.filter(n=>n>0).sort((a,b)=>a-b)
  const half=Math.floor(good.length/2),last=samples.at(-1),peak=good.at(-1)
  const middle=good.length%2?good[half]:(good[half-1]+good[half])/2
  text("rttNow",String(last||"—"))
  text("rttMedian",good.length?String(middle):"—")
  text("rttPeak",String(peak||"—"))
  text("chartEmpty",empty)
  show("chartEmpty",!good.length)
  const dot=$("rttDot")
  dot.style.display=last?"":"none"
  let path="",area="",run=""
  for(let i=0;i<samples.length;i++){
    const ms=samples[i]
    if(!ms)continue
    const x=354-12*(samples.length-1-i), y=66-60*ms/peak
    const point=x+" "+y.toFixed(2)
    path+=(run?"L":"M")+point
    if(!run)run="M"+x+" 68"
    run+="L"+point
    if(!samples[i+1]){
      if(!samples[i-1])path+="l0 0"
      area+=run+"L"+x+" 68Z"
      run=""
    }
    if(i===samples.length-1){
      dot.setAttribute("cx",x)
      dot.setAttribute("cy",y)
    }
  }
  $("rttPath").setAttribute("d",path)
  $("rttArea").setAttribute("d",area)
}
function renderHealth(v){
  if(modal!=="healthDialog")return
  const pick=$("healthPeer")
  const peerKey=JSON.stringify(v.peers)
  if(pick.dataset.peers!==peerKey){
    const selected=pick.value
    pick.replaceChildren(...v.peers.map(p=>new Option(p.device.name,String(p.slot))))
    if(v.peers.some(p=>String(p.slot)===selected))pick.value=selected
    pick.dataset.peers=peerKey
  }
  show("healthLink",v.peers.length>0)
  const peer=v.peers.find(p=>p.slot===Number(pick.value))
  const online=peer&&(v.guest?v.online:v.desk.nodes.some(n=>n.slot===peer.slot&&n.online))
  if(peer){
    const data=v.health?.[peer.slot]||{}
    text("healthNumber",String(peer.slot))
    theme($("healthNumber"),peer.slot)
    const version=data.version?"v"+data.version:""
    text("healthVersion",[peer.device.platform,version].filter(Boolean).join(" · "))
    $("healthVersion").title=$("healthVersion").textContent
    text("breaks",t("interruptions")+" "+(data.interruptions||0))
    renderHistory(online?data.samples||[]:[],t(!online?"disconnected":"rttEmpty"))
  }
  text("healthTip",t(v.paused?"pauseHint":!peer?"healthEmpty":!online?"retryHint":v.guest?"healthVia":"healthDirect"))
  text("crossSummary",$("crossings").textContent)
  text("edgeResult",t(v.last_edge||"edgeIdle"))
}
let rosterKey
function renderRoster(v){
  document.body.classList.toggle("crowded",v.desk.nodes.length>=4)
  const roster=$("roster")
  const key=JSON.stringify([v.desk.revision,v.desk.nodes,v.peers,v.self,v.guest,v.locale,v.online,v.addresses])
  const rebuild=rosterKey!==key
  rosterKey=key
  const old=roster.scrollTop
  if(rebuild)roster.replaceChildren()
  for(const n of v.desk.nodes){
    const self=n.slot===v.self
    const peer=v.peers.find(p=>p.slot===n.slot)
    const row=rebuild?document.createElement("div"):roster.querySelector('[data-slot="'+n.slot+'"]')
    if(rebuild){
      row.innerHTML='<span class="index"></span><button class="meta"><span class="device-name"><strong></strong><svg class="icon keyboard-badge" hidden><use href="#i-key"/></svg></span><small></small></button><span class="light"></span>'
      row.className="device"+(!n.online||!n.ready?" off":"")
      row.dataset.slot=n.slot
      row.querySelector(".index").textContent=n.slot
      row.querySelector("strong").textContent=n.name+(self?" · "+t("thisComputer"):"")
      row.querySelector(".keyboard-badge").setAttribute("aria-label",t("keyboardTo"))
      row.classList.toggle("focused",v.desk.tiles[selected]?.slot===n.slot)
      theme(row,n.slot)
    }
    const badge=row.querySelector(".keyboard-badge")
    badge.toggleAttribute("hidden",!(v.keyboard?.enabled&&v.keyboard?.mask&&n.slot===v.keyboard.focus))
    const meta=row.querySelector(".meta")
    const ip=self?v.addresses?.[0]:peer?.device.ip
    const tag=n.slot===1&&v.peers.length&&(!v.guest||v.online)?t("manager"):""
    const state=!n.online?t("disconnected"):!n.ready?t("notReady"):""
    const rtt=v.latency?.[n.slot], elapsed=rtt?rtt+" ms":""
    const summary=[n.platform,state||tag,elapsed].filter(Boolean).join(" · ")
    const detail=meta.lastElementChild
    if(detail.dataset.summary!==summary){
      detail.dataset.summary=summary
      detail.textContent=summary
      if(ip){
        const address=document.createElement("span")
        address.textContent=" · "+ip
        detail.append(address)
      }
    }
    meta.title=[n.name,n.platform,state||tag,ip,elapsed&&t("roundTrip")+" "+elapsed].filter(Boolean).join(" · ")
    if(!rebuild)continue
    const index=v.desk.tiles.findIndex(q=>q.slot===n.slot)
    meta.disabled=index<0
    meta.onclick=()=>{selected=index;resetView();paint()}
    if(peer&&!v.guest){
      const b=document.createElement("button")
      b.className="icon-btn"
      b.textContent="•••"
      b.title=t("manage")+" · "+n.name
      b.setAttribute("aria-label",b.title)
      b.onclick=()=>{
        activePeer=peer
        text("memberDetail",[n.platform,peer.device.ip,n.online?t("connected"):t("disconnected")].join(" · "))
        show("reconnect",!n.online)
        $("newIP").value=""
        setModal("manage",n.name)
      }
      row.append(b)
    }
    roster.append(row)
  }
  roster.scrollTop=old
  text("count",v.desk.nodes.length+" / 8")
}
function keyPeers(v) {
  return v.desk.nodes.filter(n=>n.slot!==v.self&&n.online&&n.ready&&n.key_id)
}
function renderKeyboard(v) {
  const k=v.keyboard||{}, toggle=$("keyboardToggle")
  const peers=keyPeers(v), target=v.desk.nodes.find(n=>n.slot===k.focus)
  toggle.checked=!!k.enabled
  toggle.disabled=!k.enabled&&(!peers.length||v.remote||v.paused||!v.ready)
  show("keyboardManage",k.enabled)
  $("keyboardManage").disabled=!peers.length||v.remote||v.paused||!v.ready
  const hint=v.paused?t("pauseHint"):
    !k.enabled&&v.remote?t("keyboardLocalOnly"):
    !peers.length?(v.online?t("keyboardUpgrade"):t("keyboardConnect")):
    !k.enabled?t("keyboardOff"):
    !k.ready?t("keyboardPermission"):
    !k.mask?t("keyboardWaiting"):
    !target?t("keyboardMove"):
    t("keyboardTo")+" · "+(target.slot===v.self?t("keyboardLocal"):target.name)
  text("keyboardHint",hint)
  $("keyboardHint").title=hint
  $("keyboardHint").classList.toggle("active",!!k.enabled&&!!target&&!v.paused)
  if(modal==="keyboardDialog"){
    if(toggle.disabled||v.remote||v.paused||!v.ready||!!k.enabled!==!!current?.keyboard?.enabled)closeDialog()
    else if(k.mask!==current?.keyboard?.mask)renderGrants(k)
  }
}
function renderGrants(k){
  for(const state of all("#keyboardDevices .grant-state")){
    const mutual=!!(k.mask&Number(state.dataset.bit))
    state.textContent=t(mutual?"keyboardMutual":"keyboardPending")
    state.classList.toggle("mutual",mutual)
  }
}
function chosenKeyPeers(){
  return all("#keyboardDevices input:checked").map(el=>el.value)
}
$("keyboardDevices").onchange=()=>{$("confirmKeyboard").disabled=chosenKeyPeers().length===0}
$("keyboardToggle").onchange=()=>{
  const enabled=current.keyboard?.enabled
  $("keyboardToggle").checked=!!enabled
  if(enabled){send("keyboard",{key_peers:[]});return}
  openKeyboard()
}
$("keyboardManage").onclick=openKeyboard
function openKeyboard(){
  const k=current.keyboard||{}
  const list=$("keyboardDevices")
  list.replaceChildren()
  for(const n of keyPeers(current)){
    const row=document.createElement("label"), box=document.createElement("input")
    const name=document.createElement("strong"),details=document.createElement("small")
    box.type="checkbox"
    box.value=n.key_id
    const bit=1<<(n.slot-1)
    box.checked=!!(k.selected&bit)
    name.textContent=n.slot+" · "+n.name
    details.textContent=n.platform+" · "+n.key_id.slice(0,8).toUpperCase()
    if(box.checked){
      const state=document.createElement("small")
      state.dataset.bit=bit
      state.className="grant-state"
      name.append(state)
    }
    row.append(box,name,details)
    list.append(row)
  }
  renderGrants(k)
  text("keyboardScope",t(k.enabled?"keyboardEditHint":"keyboardScope"))
  text("confirmKeyboard",t(k.enabled?"keyboardUpdate":"keyboardAllow"))
  $("confirmKeyboard").disabled=chosenKeyPeers().length===0
  setModal("keyboardDialog",t(k.enabled?"keyboardManage":"keyboardFollow"))
}
$("confirmKeyboard").onclick=()=>{
  const ids=chosenKeyPeers()
  if(!ids.length||current.remote)return
  closeDialog()
  send("keyboard",{key_peers:ids})
}

function renderConnection(v){
  const paired=v.peers.length>0
  const [label,style]=v.paused?[t("paused"),"paused"]:
    v.stage?[t("pairing"),"busy"]:v.pairing?[t("discoverable"),"busy"]:
    v.remote?[v.receiving?t("receiving"):t("controlling"),"busy"]:
    v.online&&v.ready?[t("connected"),"ready"]:paired?[t("reconnecting"),""]:[t("unpaired"),""]
  text("connection",label)
  $("connection").className="pill "+style
  text("intro",v.guest?t("memberIntro"):paired?t("layoutIntro"):t("welcome"))
  show("pause",paired||v.paused)
  $("pause").querySelector("span").textContent=t(v.paused?"resume":"pause")
  $("pause").querySelector("use").setAttribute("href",v.paused?"#i-play":"#i-pause")
  show("invite",!v.guest&&!v.pairing&&!v.paused&&v.peers.length<7)
  show("arm",!paired&&!v.paused)
  text("arm",v.pairing?t("stopPairing",v.seconds):t("startPairing"))
  show("leave",v.guest)
  show("reset",!v.guest&&paired)
  $("reset").disabled=v.remote
  show("history",!v.guest&&paired)
  $("undo").disabled=!v.can_undo||v.remote||v.guest
  $("redo").disabled=!v.can_redo||v.remote||v.guest
  const hint=v.paused?"pauseHint":v.pairing?"waitingHint":!paired?"idleHint":
    !v.online?"retryHint":v.guest?"acceptedHint":v.peers.length===7?"fullGroup":"addHint"
  text("helpJoin",t(hint))
  const mac=v.platform==="macOS"
  const notices=[]
  if(v.upgrade)notices.push(t("upgrade"))
  if(!v.ready)notices.push(t(mac?"permissionHint":"hookFailed"))
  if(v.message)notices.push(v.message)
  if(v.online&&!v.ready)text("connection",t("notReady"))
  $("connection").setAttribute("aria-label",$("connection").textContent+" · "+t("health"))
  text("message",notices.join("  "))
  show("notice",notices.length>0)
  show("grant",mac&&!v.ready)
  show("network",mac)
  show("installRow",!mac&&!!$("installDir").textContent)
  const {started,returned,received}=v.crossings
  text("crossings",[t("crossStarted")+" "+started,t("crossReturned")+" "+returned,t("crossReceived")+" "+received].join(" · "))
  show("keys",v.hotkey)
  show("alternate",!v.hotkey)
  text("alternate",t(mac?"noHotkeyMac":"noHotkeyWindows"))
  text("mod",mac?"Option":"Alt")
  show("controls",!v.guest&&paired)
  show("prefs",!v.guest)
  $("prefs").disabled=v.remote
  renderRoster(v)
  if(modal==="discover")renderNearby(v.devices)
}
const world=$("world")
function resetView(){zoom=1;pan={x:0,y:0}}
function zoomBy(factor){
  const old=zoom
  zoom=Math.max(.6,Math.min(5,zoom*factor))
  pan={x:pan.x*zoom/old,y:pan.y*zoom/old}
  paint()
}
$("minus").onclick=()=>zoomBy(1/1.25)
$("plus").onclick=()=>zoomBy(1.25)
$("fit").onclick=()=>{resetView();paint()}
for(const step of ["undo","redo"])$(step).onclick=()=>{
  if(!current.remote&&!current.guest&&!dragging&&!sliding)send("layout",{layout:{step,revision:current.desk.revision}})
}
document.addEventListener("keydown",e=>{
  if(!current||current.guest||current.remote||!languageMenu.hidden||dialog.open||e.altKey||!(e.ctrlKey||e.metaKey))return
  if(e.target.closest?.("input,select,textarea,[contenteditable]"))return
  const key=e.key.toLowerCase()
  if(key!=="z"&&key!=="y")return
  e.preventDefault()
  if(!e.repeat)$(key==="y"||e.shiftKey?"redo":"undo").click()
})
$("reset").onclick=()=>setModal("resetDialog",t("reset"))
$("confirmReset").onclick=()=>{
  closeDialog()
  send("layout",{layout:{revision:current.desk.revision,reset:true}})
}
$("canvas").onwheel=e=>{
  if(!e.ctrlKey&&!e.metaKey)return
  e.preventDefault()
  zoomBy(e.deltaY<0?1.15:1/1.15)
}
function range(id,value,unit=""){
  const el=$(id)
  el.value=String(value)
  el.style.setProperty("--pct",100*(el.value-el.min)/(el.max-el.min)+"%")
  text(id+"Val",el.value+unit)
}
function inspector(){
  const d=current.desk
  const tile=d.tiles[selected],m=tile.monitor
  const dims=draft.places[selected]
  theme($("number"),tile.slot)
  text("number",tile.slot)
  text("screenName",nameFor(selected))
  const detail=m.mmWidth?m.mmWidth+" × "+m.mmHeight+" mm":t("estimated")
  text("dimensions",m.width+" × "+m.height+"  ·  "+detail)
  text("screenHint",current.guest?t("guestHint"):current.peers.length?t("sizeHint"):t("autoHint"))
  if(current.guest)return
  range("scale",Math.round(dims.w/naturalSize(m).w*100),"%")
  range("speed",draft.speeds[tile.slot],"%")
  const anchor=$("anchor")
  const wanted=anchor.value
  anchor.replaceChildren()
  d.tiles.forEach((q,i)=>{if(i!==selected)anchor.add(new Option(q.slot+" · "+nameFor(i),String(i)))})
  if(wanted!==""&&Number(wanted)!==selected&&d.tiles[Number(wanted)])anchor.value=wanted
  show("alignRow",d.tiles.length>1)
  for(const el of all("#controls input,#controls select,#controls button"))el.disabled=current.remote
}
function paint(){
  if(!current||!draft||!draft.places.length)return
  const d=current.desk
  if(!dragging||dragging.pan)view=fitView(draft.places,world.clientWidth,world.clientHeight,zoom,pan)
  const boxes=project(draft.places,view)
  $("canvas").classList.toggle("invalid",!isConnected(draft.places))
  $("canvas").classList.toggle("zoomed",zoom>1)
  $("minus").disabled=zoom<=.6
  $("plus").disabled=zoom>=5
  const nodes=[]
  for(const [i,tile] of d.tiles.entries()){
    const b=boxes[i],m=tile.monitor
    const el=document.createElement("button")
    el.type="button"
    el.dataset.index=i
    el.className="screen"+(i===selected?" chosen":"")+(b.w<143||b.h<95?" small":"")+(b.w<94||b.h<63?" mini":"")+(current.guest||current.remote?" fixed":"")
    el.innerHTML="<b></b><span></span><small></small>"
    el.querySelector("b").textContent=tile.slot
    el.querySelector("span").textContent=nameFor(i)
    el.querySelector("small").textContent=m.width+" × "+m.height
    el.title=nameFor(i)+" · "+m.width+" × "+m.height
    el.setAttribute("aria-label",el.title)
    el.setAttribute("aria-pressed",String(i===selected))
    const inset=Math.min(6,b.w*.04,b.h*.06)
    Object.assign(el.style,{left:b.x+inset+"px",top:b.y+inset+"px",width:Math.max(3,b.w-inset*2)+"px",height:Math.max(3,b.h-inset*2)+"px"})
    theme(el,tile.slot)
    nodes.push(el)
  }
  const full=d.full_edge_ready&&draft.rules.full_edge
  for(const [i,l] of project(seams(draft.places,full),view).entries()){
    const line=document.createElement("div")
    line.className="seam"
    const shift=full?(i?2.6:-2.6):0
    Object.assign(line.style,{left:l.x+(l.w?0:shift-1.5)+"px",top:l.y+(l.h?0:shift-1.5)+"px",width:(l.w||3)+"px",height:(l.h||3)+"px"})
    nodes.push(line)
  }
  const focus=document.activeElement?.dataset.index
  world.replaceChildren(...nodes)
  if(focus!==undefined)nodes[focus]?.focus({preventScroll:true})
  for(const row of all(".device"))row.classList.toggle("focused",Number(row.dataset.slot)===d.tiles[selected].slot)
  if(!dragging&&!sliding)inspector()
}
function commit(){
  if(!isConnected(draft.places)){
    draft=editFrom(current.desk)
    paint()
    toast(t("layoutInvalid"))
    return
  }
  send("layout",{layout:draft})
}
world.onpointerdown=e=>{
  if(e.button!==0||dragging)return
  const el=e.target.closest(".screen")
  if(el)selected=Number(el.dataset.index)
  if(!el||(!current.guest&&!current.remote&&draft.places.length>1)){
    e.preventDefault()
    world.setPointerCapture(e.pointerId)
    dragging={id:e.pointerId,x:e.clientX,y:e.clientY,pan:!el,offset:pan,original:draft.places,moved:false}
    $("canvas").classList.add("dragging")
  }
  paint()
}
world.onpointermove=e=>{
  const d=dragging
  if(!d||d.id!==e.pointerId)return
  const dx=e.clientX-d.x,dy=e.clientY-d.y
  if(!d.moved&&Math.hypot(dx,dy)<3)return
  d.moved=true
  if(d.pan)pan={x:d.offset.x+dx,y:d.offset.y+dy}
  else{
    const p=d.original[selected]
    draft.places=moveTile(d.original,selected,p.x+dx/view.k,p.y+dy/view.k,Math.min(35,8/view.k))
  }
  paint()
}
function endDrag(e){
  const d=dragging
  if(!d||d.id!==e.pointerId)return
  dragging=null
  $("canvas").classList.remove("dragging")
  if(e.type!=="pointerup")draft.places=d.original
  else if(d.moved&&!d.pan)commit()
  paint()
}
world.onpointerup=endDrag
world.onpointercancel=endDrag
world.onlostpointercapture=endDrag
world.onkeydown=e=>{
  const index=e.target.dataset.index
  if(index===undefined)return
  selected=Number(index)
  if(e.key==="Enter"||e.key===" "){paint();return}
  if(current.guest||current.remote||!e.key.startsWith("Arrow"))return
  e.preventDefault()
  const step=e.shiftKey?10:1
  const p=draft.places[selected]
  const dx=e.key==="ArrowRight"?step:e.key==="ArrowLeft"?-step:0
  const dy=e.key==="ArrowDown"?step:e.key==="ArrowUp"?-step:0
  draft.places=moveTile(draft.places,selected,p.x+dx,p.y+dy,0)
  commit()
  paint()
}
for(const b of all("[data-side]"))b.onclick=()=>{
  draft.places=align(draft.places,selected,Number($("anchor").value),b.dataset.side)
  resetView()
  paint()
  commit()
}
for(const id of ["speed","scale"]){
  $(id).oninput=e=>{
    if(!sliding)sliding=draft.places
    const n=Number(e.target.value)
    range(id,n,"%")
    const tile=current.desk.tiles[selected]
    if(id==="speed")draft.speeds[tile.slot]=n
    else draft.places=resizeTile(sliding,selected,tile.monitor,n)
    paint()
  }
  $(id).onchange=()=>{sliding=null;commit();paint()}
}
const ruleUnits={push:"",dwell:" ms",corner:" px"}
for(const [id,unit] of Object.entries(ruleUnits))$(id).oninput=e=>range(id,e.target.value,unit)
$("prefs").onclick=()=>{
  editingGuard=true
  for(const [id,unit] of Object.entries(ruleUnits))range(id,draft.rules[id],unit)
  $("reverse").checked=draft.rules.reverse
  $("fullEdge").checked=!!draft.rules.full_edge
  $("fullEdge").disabled=!current.desk.full_edge_ready&&!draft.rules.full_edge
  text("fullEdgeHint",t(current.desk.full_edge_ready?"fullEdgeHint":"fullEdgeNeedsPair"))
  setModal("tuning",t("preferences"))
}
$("saveRules").onclick=()=>{
  for(const id of Object.keys(ruleUnits))draft.rules[id]=Number($(id).value)
  draft.rules.reverse=$("reverse").checked
  draft.rules.full_edge=$("fullEdge").checked
  closeDialog()
  commit()
}
window.receive=v=>{
  const key=JSON.stringify(v)
  if(!v.error&&key===lastResponse)return
  lastResponse=v.error?"":key
  const changed=current?.desk.revision!==v.desk.revision||current?.self!==v.self||current?.guest!==v.guest
  if(changed||v.error||(v.remote&&!current?.remote)){
    dragging=null
    sliding=null
    $("canvas").classList.remove("dragging")
    draft=editFrom(v.desk)
    if(editingGuard||modal==="resetDialog"||modal==="keyboardDialog")closeDialog()
    if(!current||v.self!==current.self||v.desk.tiles.length!==current.desk.tiles.length){
      selected=Math.max(0,v.desk.tiles.findIndex(q=>q.slot===v.self))
      resetView()
    }
  }
  renderLanguage(v)
  show("main",true)
  renderConnection(v)
  renderKeyboard(v)
  renderPair(v)
  renderHealth(v)
  const redraw=changed||v.error||v.remote!==current?.remote||v.locale!==current?.locale
  current=v
  if(redraw)paint()
  if(v.error)toast(v.error)
}
new ResizeObserver(paint).observe($("canvas"))
document.addEventListener("visibilitychange",()=>{if(!document.hidden)send("state")})
setInterval(()=>{if(!document.hidden)send("state")},500)
setInterval(()=>{if(modal==="discover"&&!document.hidden)send("refresh")},2500)
send("state")
