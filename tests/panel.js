function(name) {
  const check=(condition,reason)=>{if(!condition)throw new Error(reason)}
  if(dialog.open)closeDialog(false)
  if(!$("languageMenu").hidden)document.body.dispatchEvent(new Event("pointerdown",{bubbles:true}))
  const names=["Studio","Work PC","Air","ThinkPad","Living room","Studio Mini","Design","Note"]
  const docs=name.startsWith("docs-"), keyboard=name.startsWith("keyboard-")
  const permission=name.startsWith("permission-")
  const health=name.startsWith("health-")||name.startsWith("chart-"), edge=name.startsWith("edge-"), active=name.startsWith("active-")
  const manage=name.startsWith("manage-")
  const language=name.startsWith("language-"),help=name.startsWith("help-")
  const count=keyboard||docs||health||manage?3:permission||language||help||edge||active?2:{start:1,pair:1,group:2,eight:8,guest:3,discover:2,rules:2,compact:3}[name]
  const nodes=names.slice(0,count).map((label,i)=>({
    name:label,key_id:String(i+1).repeat(64),platform:i%2?"Windows":"macOS",slot:i+1,speed:i===1?95:100,ready:true,online:true
  }))
  const tiles=nodes.map((n,i)=>({
    slot:n.slot,monitor:{key:"a",left:0,top:0,width:i%2?1920:2560,height:i%2?1080:1440,mmWidth:600,mmHeight:338},
    speed:n.speed,place:{x:i%4*600,y:Math.floor(i/4)*338,w:600,h:338}
  }))
  if(count===2)tiles[1].place={x:600,y:48,w:515,h:290}
  const locale=docs||permission||keyboard||health||manage||edge||active?name.slice(name.indexOf("-")+1):["eight","discover","compact","help-compact"].includes(name)?"en":["guest","pair","help-mac"].includes(name)?"zh-Hant":"zh-Hans"
  if(docs) {
    tiles[1].place={x:600,y:40,w:530,h:298}
    tiles[1].monitor.mmWidth=530
    tiles[1].monitor.mmHeight=298
    tiles[2].place={x:120,y:-225,w:360,h:225}
    tiles[2].monitor={...tiles[2].monitor,width:1728,height:1080,mmWidth:360,mmHeight:225}
  }
  const guest=name==="guest"
  const v={name:"Studio",locale,platform:guest?"Windows":"macOS",self:guest?2:1,guest,
    ready:true,hotkey:true,crossings:{started:0,returned:0,received:0},addresses:["192.168.1.5"],online:count>1,devices:[],peers:[],
    desk:{tiles,nodes,revision:casesRevision(),rules:{dwell:50,push:8,corner:16,reverse:false}}}
  function casesRevision(){return (current?.desk?.revision||0)+1}
  v.peers=(guest?nodes.slice(0,1):nodes.slice(1)).map(n=>({device:{...n,ip:"192.168.1."+(n.slot+4)},slot:n.slot,speed:100}))
  if((language||help)&&!name.endsWith("-mac")){
    nodes[0].platform=v.platform="Windows"
    nodes[1].platform="macOS"
    nodes[1].name=v.peers[0].device.name="Mac mini"
    v.peers[0].device.platform="macOS"
  }
  if(keyboard){
    v.latency={2:7}
    v.keyboard={enabled:false,ready:false,mask:0,focus:0}
  }
  if(health||manage||edge||active||docs){
    v.latency={2:5}
    v.health={2:{version:"0.5.0",samples:[3,4,6,3,7,6,6,3,2,5,4,3,8,4,6,5,3,4,13,7,6,4,3,7,5,3,4,6,4,5],interruptions:1}}
    v.keyboard={enabled:true,ready:true,selected:manage?6:2,mask:2,focus:2}
    v.can_undo=true
    v.desk.rules={dwell:0,push:1,corner:8,reverse:false,full_edge:edge||active}
    v.desk.full_edge_ready=edge||active
    v.crossings={started:42,returned:42,received:8}
    v.last_edge="edgeBack"
  }
  if(name==="pair")Object.assign(v,{pairing:true,stage:"approve",ticket:"test-session",code:"00001111",candidate:"Desk",candidate_ip:"192.168.1.9",seconds:60})
  if(name==="discover")v.devices=[{name:"Desk <b>2</b>",platform:"macOS",ip:"192.168.1.10",id:"fake"}]
  if(permission){
    window.receive({...v,ready:false})
    check(!$("notice").hidden&&!$("grant").hidden&&$("message").textContent===t("permissionHint"),"missing permission recovery")
    check($("connection").textContent===t("notReady"),"pairing hid the permission failure")
    v.desk.revision=casesRevision()
  }
  window.receive(v)
  if(permission)check($("notice").hidden&&$("grant").hidden&&$("connection").textContent===t("connected"),"stale permission warning after approval")
  check(document.documentElement.lang===locale,"wrong language")
  check(all(".screen").length===count&&all(".device").length===count,"missing displays or roster")
  check(!$("main").hidden,"main hidden")
  if(manage){
    const actions=[],previous=post
    post=raw=>actions.push(JSON.parse(raw))
    $("keyboardManage").click()
    const states=()=>all("#keyboardDevices .grant-state").map(el=>el.textContent)
    check(chosenKeyPeers().length===2&&states().join()=== [t("keyboardMutual"),t("keyboardPending")].join(),"wrong approval state")
    all("#keyboardDevices input")[0].click()
    window.receive({...v,keyboard:{...v.keyboard,mask:6}})
    check(states()[1]===t("keyboardMutual")&&chosenKeyPeers().length===1,"approval failed to refresh or reset pending edits")
    $("confirmKeyboard").click()
    check(!dialog.open&&actions[0]?.key_peers.join()===nodes[2].key_id,"changed the wrong keyboard peer")
    window.receive(v)
    $("keyboardManage").click()
    window.receive({...v,keyboard:{enabled:false,mask:0,ready:false}})
    check(!dialog.open&&actions.length===1,"tray stop failed to dismiss the old approval dialog")
    window.receive(v)
    $("keyboardManage").click()
    post=previous
  }
  if(health){
    $("connection").click()
    check(dialog.open&&!$("healthDialog").hidden&&$("healthPeer").options.length===2,"missing direct links")
    check($("rttNow").textContent==="5"&&$("rttPeak").textContent==="13"&&$("rttMedian").textContent==="4.5","wrong RTT summary")
    check($("healthVersion").textContent.includes("0.5.0")&&$("edgeResult").textContent.includes(t("edgeBack")),"missing version or crossing outcome")
    check($("rttPath").getAttribute("d")&&!$("rttPath").getAttribute("d").includes("NaN"),"missing RTT chart")
    const choose=$("healthPeer")
    choose.value="3"
    choose.dispatchEvent(new Event("change"))
    check($("rttNow").textContent==="—"&&!$("rttPath").getAttribute("d"),"stale connection metrics")
    const missing={...v,health:{...v.health,3:{samples:[3,0,6,0],interruptions:0}}}
    window.receive(missing)
    check(choose.value==="3"&&$("rttNow").textContent==="—"&&$("rttMedian").textContent==="4.5","missing data treated as zero")
    check(($("rttPath").getAttribute("d").match(/M/g)||[]).length===2,"graph should leave breaks")
    choose.value="2"
    window.receive(v)
  }
  if(edge||active){
    const requests=[],previous=post
    post=raw=>requests.push(JSON.parse(raw))
    check(all(".seam").length===2,"missing full-edge preview")
    check(!$("undo").disabled&&$("redo").disabled,"wrong history buttons")
    $("undo").click()
    check(requests[0]?.layout.step==="undo"&&requests[0].layout.revision===v.desk.revision,"missing undo request")
    window.receive({...v,can_redo:true})
    $("redo").click()
    check(requests[1]?.layout.step==="redo","missing redo request")
    window.receive({...v,remote:true})
    check($("undo").disabled&&$("redo").disabled&&$("keyboardManage").disabled,"allowed editing on remote")
    window.receive(v)
    $("keyboardManage").click()
    check(dialog.open&&chosenKeyPeers()[0]===nodes[1].key_id,"current selection not shown")
    closeDialog()
    $("prefs").click()
    check($("fullEdge").checked&&!$("fullEdge").disabled,"preference not restored")
    $("fullEdge").click()
    $("saveRules").click()
    check(!requests[2]?.layout.rules.full_edge&&requests[2].layout.rules.push===1,"full edge preference did not save")
    post=previous
    window.receive({...v,desk:{...v.desk,revision:casesRevision()}})
    if(edge)$("prefs").click()
  }
  if(keyboard){
    const actions=[],previous=post
    post=raw=>actions.push(JSON.parse(raw))
    const toggle=$("keyboardToggle")
    check(toggle&&!toggle.checked&&!toggle.disabled,"keyboard switch not off")
    check(document.querySelector('.device[data-slot="2"] small').textContent.includes("7 ms"),"direct RTT missing")
    toggle.click()
    check(dialog.open&&!toggle.checked&&actions.length===0&&$("confirmKeyboard").disabled,"implicit keyboard consent")
    $("keyboardDialog").querySelector('[data-action="close"]').click()
    check(!dialog.open&&actions.length===0,"sent after cancellation")
    toggle.click()
    const peers=all("#keyboardDevices input")
    check(peers.length===2&&!peers.some(e=>e.checked),"unwanted guest selected")
    peers[0].click()
    $("confirmKeyboard").click()
    check(actions[0]?.op==="keyboard"&&actions[0].key_peers.join("")===nodes[1].key_id,"wrong scope")
    const approved={...v,keyboard:{enabled:true,ready:true,mask:2,focus:2}}
    window.receive(approved)
    check(toggle.checked&&$("keyboardHint").textContent.includes(nodes[1].name),"missing keyboard destination")
    toggle.click()
    check(!dialog.open&&actions[1]?.key_peers.length===0,"disable not immediate")
    window.receive({...v,remote:true,receiving:true})
    check(toggle.disabled,"remote mouse can grant keyboard access")
    window.receive({...v,desk:{...v.desk,nodes:nodes.map(n=>({...n,key_id:""}))}})
    check(toggle.disabled,"legacy keyboard switch enabled")
    window.receive(v)
    toggle.click()
    window.receive({...v,desk:{...v.desk,revision:casesRevision()}})
    check(!dialog.open&&actions.length===2,"stale keyboard scope survived group change")
    post=previous
    window.receive(v)
    toggle.click()
  }
  if(help){
    document.querySelector('[data-action="help"]').click()
    check(dialog.open&&$("buildVersion")?.textContent==="0.5.0-test","installed version missing")
    const totals=()=>$("crossings")?.textContent.match(/\d+/g)?.join(",")
    check(totals()==="0,0,0","missing zero crossing counts")
    window.receive({...v,crossings:{started:14,returned:13,received:2}})
    check(dialog.open&&totals()==="14,13,2","crossing counts did not refresh in help")
    check($("installRow").hidden===(v.platform==="macOS"),"incorrect path visibility")
    if(v.platform==="Windows")check($("installDir").textContent===String.raw`D:\常用工具\Applications & Software\MouseFerry`,"wrong installation folder")
    check(dialog.scrollWidth<=dialog.clientWidth+1,"help text overflow")
    if(name==="help-windows")check(dialog.scrollHeight<=dialog.clientHeight+1,"help actions below the fold at the normal window size")
    dialog.scrollTop=dialog.scrollHeight
    check($("quit").getBoundingClientRect().bottom<=dialog.getBoundingClientRect().bottom+1,"cannot reach help actions")
    dialog.scrollTop=0
  }
  if(language){
    const trigger=$("language"), menu=$("languageMenu")
    check(menu&&menu.hidden,"language menu not initially closed")
    const items=all("#languageMenu [role=menuitemradio]")
    const key=(el,key)=>el.dispatchEvent(new KeyboardEvent("keydown",{key,bubbles:true,cancelable:true}))
    const previous=post, requests=[]
    post=raw=>requests.push(JSON.parse(raw))
    trigger.click()
    check(!menu.hidden&&items.length===4&&items[0].getAttribute("aria-checked")==="true","missing system choice")
    key(items[0],"End")
    check(document.activeElement===items[3],"menu keyboard navigation")
    key(items[3],"Escape")
    check(menu.hidden&&document.activeElement===trigger&&requests.length===0,"escape did not cancel")
    trigger.click()
    key(items[0],"Tab")
    check(menu.hidden&&document.activeElement===trigger&&requests.length===0,"tab did not dismiss the menu")
    key(trigger,"ArrowDown")
    const choice=items.find(i=>i.value==="zh-Hant")
    choice.click()
    check(menu.hidden&&requests.length===1&&requests[0].op==="language"&&requests[0].language==="zh-Hant","language not submitted")
    window.receive({...v,language:"zh-Hant",locale:"zh-Hant"})
    trigger.click()
    check(choice.getAttribute("aria-checked")==="true"&&trigger.textContent.includes(languages["zh-Hant"].languageName),"selection missing")
    document.body.dispatchEvent(new Event("pointerdown",{bubbles:true}))
    check(menu.hidden,"outside click did not dismiss")
    trigger.click()
    items[0].click()
    check(requests[1]?.language==="","system default not submitted")
    window.receive(v)
    trigger.click()
    const bounds=menu.getBoundingClientRect()
    check(bounds.left>=0&&bounds.right<=innerWidth+1&&bounds.bottom<=innerHeight,"menu clipped")
    check($("connection").textContent===t("connected"),"switch changed connection")
    post=previous
  }
  if(name==="start")check(!$("invite").hidden&&!$("arm").hidden,"pairing roles missing")
  if(name==="pair")check(dialog.open&&!$("approve").hidden&&$("digits").textContent==="0000 1111"&&!$("consent").hidden,"approval")
  if(name==="group"){
    check($("anchor").options.length===1,"missing anchor")
    const actions=[]
    const previous=post
    post=raw=>actions.push(JSON.parse(raw))
    $("speed").value=110
    $("speed").dispatchEvent(new Event("input"))
    $("speed").dispatchEvent(new Event("change"))
    check(actions[0]?.op==="layout"&&actions[0].layout.speeds[1]===110,"speed trim")
    document.querySelector('[data-side="top"]').click()
    check(actions[1].layout.places[0].y===-290,"alignment")
    $("plus").click()
    $("fit").click()
    $("reset").click()
    check(dialog.open&&!$("resetDialog").hidden&&actions.length===2,"reset happened without confirmation")
    $("resetDialog").querySelector('[data-action="close"]').click()
    check(!dialog.open&&actions.length===2,"cancel reset modified settings")
    $("reset").click()
    window.receive({...v,desk:{...v.desk,revision:casesRevision()}})
    check(!dialog.open&&actions.length===2,"reset survived a layout change")
    $("reset").click()
    window.receive({...current,remote:true})
    check(!dialog.open&&$("reset").disabled&&actions.length===2,"reset stayed active during remote control")
    window.receive({...current,remote:false})
    $("reset").click()
    $("confirmReset").click()
    check(!dialog.open&&actions.length===3&&actions[2].layout.reset&&actions[2].layout.revision===current.desk.revision,"confirmed reset not sent")
    post=previous
    window.receive({...v,desk:{...v.desk,revision:casesRevision()}})
  }
  if(name==="eight"){
    check($("invite").hidden,"ninth machine can be invited")
    check($("roster").scrollHeight<=$("roster").clientHeight+2,"devices clipped")
  }
  if(name==="guest")check($("controls").hidden&&$("invite").hidden&&!$("leave").hidden&&$("prefs").hidden,"member permissions")
  if(name==="discover"){
    $("invite").click()
    check(dialog.open&&document.querySelector(".found strong").textContent==="Desk <b>2</b>"&&!document.querySelector(".found b"),"unsafe device name")
  }
  if(name==="rules"){
    $("prefs").click()
    check(dialog.open&&$("dwell").value==="50"&&$("push").value==="8","rule settings")
  }
  check(!document.body.innerText.includes("undefined"),"untranslated text")
  return "ok"
}
