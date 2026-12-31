"use strict"

function editFrom(d) {
  return {
    revision:d.revision, rules:{...d.rules},
    places:d.tiles.map(t=>({...t.place})),
    speeds:Object.fromEntries(d.nodes.map(n=>[n.slot,n.speed]))
  }
}

function fitView(places,width,height,zoom=1,pan={x:0,y:0}) {
  const x=Math.min(...places.map(p=>p.x)), y=Math.min(...places.map(p=>p.y))
  const w=Math.max(...places.map(p=>p.x+p.w))-x, h=Math.max(...places.map(p=>p.y+p.h))-y
  const k=Math.max(0.001,Math.min((width-64)/w,(height-60)/h,0.72))*zoom
  const ox=width/2-(x+w/2)*k+pan.x, oy=height/2-(y+h/2)*k+pan.y
  return {k,ox,oy,boxes:project(places,{k,ox,oy})}
}
function project(places,{k,ox,oy}) {
  return places.map(p=>({x:p.x*k+ox,y:p.y*k+oy,w:p.w*k,h:p.h*k}))
}
function intersects(a,b) {
  return a.x<b.x+b.w&&b.x<a.x+a.w&&a.y<b.y+b.h&&b.y<a.y+a.h
}
function isConnected(places) {
  if(!places.length||places.some((p,i)=>places.slice(0,i).some(q=>intersects(p,q))))return false
  const seen=new Set([0])
  for(const i of seen) {
    const a=places[i]
    places.forEach((b,j)=>{
      if((a.x<b.x+b.w&&b.x<a.x+a.w)||(a.y<b.y+b.h&&b.y<a.y+a.h))seen.add(j)
    })
  }
  return seen.size===places.length
}
function moveTile(places,index,x,y,tolerance) {
  const p={...places[index],x:Math.round(x),y:Math.round(y)}
  const rest=places.filter((_,i)=>i!==index)
  function snap(axis,length){
    let value=p[axis], best=tolerance+0.01
    for(const q of rest){
      for(const t of [q[axis]-p[length],q[axis]+q[length],q[axis],q[axis]+q[length]-p[length],Math.round(q[axis]+(q[length]-p[length])/2)]){
        const diff=Math.abs(p[axis]-t)
        if(diff<best){value=t;best=diff}
      }
    }
    return value
  }
  p.x=snap("x","w")
  p.y=snap("y","h")
  if(rest.some(q=>intersects(p,q))) {
    const xs=new Set([p.x]),ys=new Set([p.y])
    for(const q of rest){xs.add(q.x-p.w).add(q.x+q.w);ys.add(q.y-p.h).add(q.y+q.h)}
    let best=Infinity,safe
    for(const nx of xs)for(const ny of ys){
      const distance=(nx-p.x)**2+(ny-p.y)**2
      if(distance>=best)continue
      const candidate={...p,x:nx,y:ny}
      if(!rest.some(q=>intersects(candidate,q))){safe=candidate;best=distance}
    }
    Object.assign(p,safe)
  }
  return places.map((q,i)=>i===index?p:q)
}

function naturalSize(m){
  if(m.mmWidth&&m.mmHeight)return {w:m.mmWidth,h:m.mmHeight}
  const k=300/Math.min(m.width,m.height)
  return {w:Math.min(6000,Math.round(m.width*k)),h:Math.min(6000,Math.round(m.height*k))}
}
function resizeTile(places,index,monitor,percent) {
  const p=places[index], raw=naturalSize(monitor)
  const w=Math.round(raw.w*percent/100),h=Math.round(raw.h*percent/100)
  const next=places.map((q,i)=>i===index?{...q,w,h}:q)
  return moveTile(next,index,p.x+(p.w-w)/2,p.y+(p.h-h)/2,3)
}
function align(places,index,anchor,side) {
  const r=places[anchor],p=places[index]
  let x=r.x+(r.w-p.w)/2,y=r.y+(r.h-p.h)/2
  if(side==="left")x=r.x-p.w
  if(side==="right")x=r.x+r.w
  if(side==="top")y=r.y-p.h
  if(side==="bottom")y=r.y+r.h
  return moveTile(places,index,x,y,0)
}
function seams(places,fullEdge=false) {
  if(fullEdge&&places.length===2){
    const [a,b]=places
    if(a.y<b.y+b.h&&b.y<a.y+a.h&&!intersects(a,b)){
      const [l,r]=a.x<b.x?[a,b]:[b,a]
      return [{x:l.x+l.w,y:l.y,w:0,h:l.h},{x:r.x,y:r.y,w:0,h:r.h}]
    }
    if(a.x<b.x+b.w&&b.x<a.x+a.w&&!intersects(a,b)){
      const [t,bottom]=a.y<b.y?[a,b]:[b,a]
      return [{x:t.x,y:t.y+t.h,w:t.w,h:0},{x:bottom.x,y:bottom.y,w:bottom.w,h:0}]
    }
  }
  const segments=[]
  places.forEach((a,i)=>{
    for(const b of places.slice(i+1)){
      const x=Math.max(a.x,b.x),y=Math.max(a.y,b.y)
      const w=Math.min(a.x+a.w,b.x+b.w)-x,h=Math.min(a.y+a.h,b.y+b.h)-y
      if((w>0&&h===0)||(h>0&&w===0))segments.push({x,y,w,h})
    }
  })
  return segments
}
if(typeof module!=="undefined")module.exports={fitView,moveTile,isConnected,editFrom,resizeTile,align,seams,naturalSize}
