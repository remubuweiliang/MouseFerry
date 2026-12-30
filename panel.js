"use strict"

const $ = id => document.getElementById(id)
const all = selector => Array.from(document.querySelectorAll(selector))
const show = (id, yes) => { $(id).hidden = !yes }
const text = (id, value) => { if ($(id).textContent !== value) $(id).textContent = value }
const dialog = $("dialog")
let current, draft, dragging, slider, rects, devicesKey, modal, ticket, toastTimeout
let lastResponse = ""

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
  if (modal === type && dialog.open) return
  modal=type
  text("dialogTitle",title)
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
    case "help":setModal("help","使用帮助");break
    case "forget":setModal("forget","解除与这台电脑的配对？");break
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
  if(code.length!==8){toast("请输入 Windows 上的 8 位配对码");return}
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
  const titles={connecting:"正在建立连接",enter:"输入配对码",show:"在 Mac 上输入配对码",compare:"请在 Windows 上确认",approve:"允许这台 Mac 控制鼠标？",saving:"正在保存配对"}
  const details={
    connecting:"正在与对方建立加密连接，请稍候。",
    enter:"请输入 Windows 屏幕上显示的 8 位数字。",
    show:"请在你选择的 Mac 上输入下方 8 位数字。若不是你发起的请求，请关闭此窗口。",
    compare:"请核对 Windows 显示的数字与下方一致，再到 Windows 上允许控制。",
    approve:"请先核对 Mac 上显示的数字。只有数字完全一致，且是你发起的配对，才允许连接。",
    saving:"请稍候。"
  }
  setModal("pair",titles[v.stage])
  text("dialogTitle",titles[v.stage])
  text("instructions",details[v.stage])
  text("candidate",[v.candidate,v.candidate_ip].filter(Boolean).join("   ·   "))
  ticket=v.ticket
  show("digits",!!v.code)
  text("digits",v.code?v.code.slice(0,4)+" "+v.code.slice(4):"")
  show("verify",entering)
  show("approve",v.stage==="approve")
  $("time").parentElement.hidden=!v.seconds
  text("time",String(v.seconds||0))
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
    list.innerHTML='<div class="searching"><svg class="icon"><use href="#i-wifi"/></svg>正在查找附近的电脑…</div>'
    return
  }
  for(const d of devices){
    const item=document.createElement("button")
    item.className="found"
    item.innerHTML="<span><strong></strong><small></small></span><span>配对 →</span>"
    item.querySelector("strong").textContent=d.name
    item.querySelector("small").textContent=d.ip
    item.onclick=()=>send("join",{ip:d.ip,id:d.id})
    list.append(item)
  }
}
function renderConnection(v) {
  const win=v.receiver, peer=v.peer, idle=!peer&&!v.paused
  document.body.classList.toggle("receiver",win)
  const [label,style]=v.paused?["已暂停","paused"]:
    v.stage?["配对中","busy"]:v.remote?[win?"Mac 正在控制":"正在控制 Windows","busy"]:
    v.online?["已连接","ready"]:peer?[win?"等待 Mac":"正在重连","busy"]:
    v.pairing?["可被发现","busy"]:["未配对",""]
  text("connection",label)
  $("connection").className="pill "+style
  show("pause",!!peer||v.paused)
  $("pause").querySelector("span").textContent=v.paused?"继续共享":"暂停共享"
  $("pause").setAttribute("aria-label",v.paused?"继续共享":"暂停共享")
  $("pause").querySelector("use").setAttribute("href",v.paused?"#i-play":"#i-pause")
  text("mod",win?"Alt":"Option")
  show("keys",v.hotkey)
  show("alternate",!v.hotkey)
  text("alternate",win?"快捷键已被占用，可从托盘暂停":"快捷键已被占用，跨屏时按住 Ctrl + Option 移动鼠标可收回")
  text("title",win?"接收鼠标":"屏幕布局")
  text("intro",win?"用配对 Mac 上的鼠标操作这台 Windows 电脑。":"拖动 Windows 屏幕，让它与桌面上的实际位置一致。")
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
    text("pcAddress",v.addresses?.join("\n")||"未连接")
    text("arm",v.pairing?"停止配对 · "+(v.seconds||0)+" 秒":"开启配对")
  }
  text("pairTitle",peer?"配对设备":win?"与 Mac 配对":"连接 Windows")
  text("waitText",v.paused?"已暂停共享。重新开始时，请点击右上方的「继续共享」。":
    v.pairing?"请在 Mac 上选择这台电脑。收到请求后，这里会显示 8 位配对码。":
    "开启后，局域网中的 Mac 可以在两分钟内发现这台电脑。你需要手动确认每一次新配对。")
  if(peer){
    text("peerName",peer.name)
    text("peerIP",peer.ip)
    text("pairedTip",v.paused?"共享已暂停，配对关系仍然保留。":
      !v.online?"请保持两台电脑在同一局域网，并打开 MouseFerry。连接恢复后将自动重连。":
      win?"已允许这台 Mac。可在 Mac 上调整屏幕位置和鼠标偏好。":
      !v.ready?"连接已建立。完成辅助功能授权后即可跨屏。":
      "从蓝线处推过边缘，沿原边滑回 Mac。")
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
  text("offsetTitle",row?"上下偏移":"左右偏移")
  text("scaleTitle",row?"相对高度":"相对宽度")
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
