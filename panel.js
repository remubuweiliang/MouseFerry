"use strict"

const $ = id => document.getElementById(id)
const all = selector => Array.from(document.querySelectorAll(selector))
const show = (id, yes) => { $(id).hidden = !yes }
const text = (id, value) => { if ($(id).textContent !== value) $(id).textContent = value }
const dialog = $("dialog")
let current, draft, dragging, slider, rects, devicesKey, modal, ticket, toastTimeout
let lastResponse = ""
let labels = languages.en
const t = (key, seconds) => (labels[key] ?? languages.en[key]).replace("{seconds}", String(seconds ?? 0))

for (const [code, dict] of Object.entries(languages)) {
  const option = new Option(dict.languageName, code)
  option.lang = code
  $("language").add(option)
}
$("language").onchange = e => send("language", {language: e.target.value})

function renderLanguage(v) {
  $("language").value = v.language || ""
  if (current?.locale === v.locale) return
  labels = languages[v.locale] || languages.en
  document.documentElement.lang = v.locale
  all("[data-i18n]").forEach(el => { el.textContent = t(el.dataset.i18n) })
  for (const [key, attr] of [["label","aria-label"],["tip","title"],["placeholder","placeholder"]]) {
    all("[data-"+key+"]").forEach(el => el.setAttribute(attr, t(el.dataset[key])))
  }
  devicesKey = null
  show("toast", false)
  if (modal === "help") text("dialogTitle", t("help"))
  if (modal === "forget") text("dialogTitle", t("forgetTitle"))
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
  text("dialogTitle",title)
  if (modal === type && dialog.open) return
  modal=type
  show("pairDialog",type==="pair")
  show("help",type==="help")
  show("forgetDialog",type==="forget")
  if (!dialog.open) dialog.showModal()
}
function closeDialog(cancel=true) {
  if (modal==="pair" && cancel) send("cancel")
  if (dialog.open) dialog.close()
  modal=null
  ticket=null
  $("code").value=""
  show("toast",false)
}
dialog.addEventListener("cancel",e=>{e.preventDefault();closeDialog()})
all("[data-action]").forEach(el=>el.onclick=()=>{
  switch(el.dataset.action){
    case "close":closeDialog();break
    case "help":setModal("help",t("help"));break
    case "forget":setModal("forget",t("forgetTitle"));break
  }
})
$("confirmForget").onclick=()=>{closeDialog();send("forget")}
$("grant").onclick=()=>post("permission")
$("network").onclick=()=>post("network")
$("quit").onclick=()=>post("quit")
$("pause").onclick=()=>send(current.paused?"resume":"pause")
$("arm").onclick=()=>send(current.pairing?"cancel":"open")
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
  if(ip)send("join",{ip})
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
    item.querySelector("small").textContent=d.ip
    item.onclick=()=>send("join",{ip:d.ip,id:d.id})
    list.append(item)
  }
}
function renderConnection(v) {
  const win=v.receiver, peer=v.peer, idle=!peer&&!v.paused
  document.body.classList.toggle("receiver",win)
  const [label,style]=v.paused?[t("paused"),"paused"]:
    v.stage?[t("pairing"),"busy"]:v.remote?[win?t("receiving"):t("controlling"),"busy"]:
    v.online?[t("connected"),"ready"]:peer?[win?t("waitingMac"):t("reconnecting"),"busy"]:
    v.pairing?[t("discoverable"),"busy"]:[t("unpaired"),""]
  text("connection",label)
  $("connection").className="pill "+style
  show("pause",!!peer||v.paused)
  const pauseLabel=t(v.paused?"resume":"pause")
  $("pause").querySelector("span").textContent=pauseLabel
  $("pause").setAttribute("aria-label",pauseLabel)
  $("pause").querySelector("use").setAttribute("href",v.paused?"#i-play":"#i-pause")
  text("mod",win?"Alt":"Option")
  show("keys",v.hotkey)
  show("alternate",!v.hotkey)
  text("alternate",win?t("noHotkeyWindows"):t("noHotkeyMac"))
  text("title",win?t("receiver"):t("layout"))
  text("intro",win?t("receiverIntro"):t("layoutIntro"))
  for(const id of ["mac","seam","reset","controls","options","network"])show(id,!win)
  for(const id of ["pc-info","safety"])show(id,win)
  show("refresh",!win&&idle)
  show("find",!win&&idle)
  show("waiting",!peer&&(win||v.paused))
  show("paired",!!peer)
  show("reconnect",!!peer&&!win&&!v.online&&!v.paused)
  show("permission",!win&&!v.ready&&!v.paused)
  show("arm",win&&!v.paused)
  $("win").disabled=win
  if(win){
    text("pcName",v.name)
    text("pcAddress",v.addresses?.join("\n")||t("disconnected"))
    text("arm",v.pairing?t("stopPairing",v.seconds):t("startPairing"))
  }
  text("pairTitle",peer?t("pairedDevice"):win?t("pairMac"):t("connectWindows"))
  text("waitText",v.paused?t("pauseHint"):
    v.pairing?t("waitingHint"):
    t("idleHint"))
  if(peer){
    text("peerName",peer.name)
    text("peerIP",peer.ip)
    text("pairedTip",v.paused?t("pausedHint"):
      !v.online?t("retryHint"):
      win?t("acceptedHint"):
      !v.ready?t("grantHint"):
      t("crossHint"))
  }else if(!win)renderNearby(v.devices||[])
  text("message",v.message||"")
  show("message",!!v.message&&!v.paused)
}

function place(id,rect) {
  const el=$(id), {x,y,w,h}=rect
  Object.assign(el.style,{left:x+"px",top:y+"px",width:w+"px",height:h+"px"})
  el.style.setProperty("--label",Math.max(11,Math.min(24,w/10.5,h/5.7))+"px")
  el.style.setProperty("--bezel",Math.min(w,h)/12+"px")
  el.classList.toggle("tiny",w<117||h<74)
  el.classList.toggle("mini",w<75||h<46)
}
function range(id,n,label,center=false) {
  const el=$(id)
  el.value=n
  const fraction=(n-Number(el.min))*100/(Number(el.max)-Number(el.min))
  el.style.setProperty("--low",(center?Math.min(50,fraction):0)+"%")
  el.style.setProperty("--pct",(center?Math.max(50,fraction):fraction)+"%")
  text(id+"Val",label)
}
function resolution(s) {return s?.width&&s?.height?s.width+" × "+s.height:""}
function paint() {
  if(!current||!draft)return
  const {screen,other,receiver}=current
  const width=$("canvas").clientWidth,height=$("canvas").clientHeight
  text("localSize",resolution(screen))
  text("peerSize",receiver?resolution(screen):resolution(other))
  show("preview",!receiver && Math.abs(draft.offset)<32 && draft.scale<=120)
  if(receiver){
    const ratio=screen.width/screen.height||16/9
    const w=Math.min(width*.71,(height-85)*ratio,390),h=w/ratio
    place("win",{x:(width-w)/2,y:(height-h)/2-10,w,h})
    return
  }
  const {side,offset,scale,speed,reverse}=draft
  const row=horizontal(side)
  $("canvas").classList.toggle("vertical",!row)
  rects=screens(draft,screen,other,width,height)
  const {mac:a,win:b}=rects
  place("mac",a)
  place("win",b)
  const left=Math.max(a.x,b.x), top=Math.max(a.y,b.y)
  place("seam",row?
    {x:left-11.5,y:top,w:3,h:Math.min(a.y+a.h,b.y+b.h)-top}:
    {x:left,y:top-8.5,w:Math.min(a.x+a.w,b.x+b.w)-left,h:3})
  all("[data-side]").forEach(el=>el.setAttribute("aria-pressed",String(el.dataset.side===side)))
  text("offsetTitle",row?t("verticalOffset"):t("horizontalOffset"))
  text("scaleTitle",row?t("scaleHeight"):t("scaleWidth"))
  $("offset").min=-limit(scale)
  $("offset").max=limit(scale)
  range("offset",offset,(offset>0?"+":"")+offset+"%",true)
  range("scale",scale,scale+"%")
  range("speed",speed,speed+"%")
  $("reverse").checked=reverse
}
function commit() {
  paint()
  lastResponse=""
  send("layout",{layout:draft})
}
function setSide(side) { draft.side=side;draft.offset=0;commit() }
all("[data-side]").forEach(el=>el.onclick=()=>setSide(el.dataset.side))
$("reset").onclick=()=>{Object.assign(draft,{side:"right",offset:0,scale:100});commit()}
for(const id of ["speed","offset","scale"]){
  const el=$(id)
  el.oninput=()=>{
    slider=id
    draft[id]=Number(el.value)
    draft.offset=clampOffset(draft.scale,draft.offset)
    paint()
  }
  el.onchange=()=>{slider=null;commit()}
  el.onblur=()=>{if(slider===id){slider=null;commit()}}
}
$("reverse").onchange=()=>{draft.reverse=$("reverse").checked;commit()}
$("win").onkeydown=e=>{
  const side={ArrowLeft:"left",ArrowRight:"right",ArrowUp:"top",ArrowDown:"bottom"}[e.key]
  if(side){e.preventDefault();setSide(side)}
}
$("win").onpointerdown=e=>{
  if(e.button!==0||dragging||current.receiver)return
  e.preventDefault()
  const {win,mac}=rects
  dragging={id:e.pointerId,mac,dx:win.x+win.w/2-e.clientX,dy:win.y+win.h/2-e.clientY,original:{...draft}}
  $("win").setPointerCapture(e.pointerId)
  $("canvas").classList.add("dragging")
}
$("win").onpointermove=e=>{
  if(!dragging||dragging.id!==e.pointerId)return
  Object.assign(draft,dragTo(dragging.mac,e.clientX+dragging.dx,e.clientY+dragging.dy,draft.scale))
  paint()
}
function endDrag(e) {
  if(!dragging||dragging.id!==e.pointerId)return
  if(e.type==="pointercancel")draft=dragging.original
  dragging=null
  $("canvas").classList.remove("dragging")
  commit()
}
$("win").onpointerup=endDrag
$("win").onpointercancel=endDrag
$("win").onlostpointercapture=endDrag

window.receive=v=>{
  const key=JSON.stringify(v)
  if(!v.error&&lastResponse===key)return
  lastResponse=v.error?"":key
  if(!dragging&&!slider)draft={...v.layout}
  renderLanguage(v)
  show("main",true)
  renderConnection(v)
  renderPair(v)
  current=v
  paint()
  if(v.error)toast(v.error)
}
new ResizeObserver(paint).observe($("canvas"))
document.addEventListener("visibilitychange",()=>{if(!document.hidden)send("state")})
setInterval(()=>{if(!document.hidden)send("state")},500)
send("state")
