const test = require("node:test")
const assert = require("node:assert/strict")
const {screens, dragTo, limit} = require("./layout.js")
const local={width: 1920,height: 1080}, other={width: 2560,height: 1440}

test("Windows 屏幕在指定方向，接缝偏移与后端比例一致",()=>{
 for(const side of ["left","right","top","bottom"]){
  const l={side,scale:70,offset:15}
  const {mac,win}=screens(l,local,other,560,278)
  assert.ok(mac.w>0&&win.w>0)
  const horizontal=side==="right"||side==="left"
  if(side==="right")assert.ok(win.x>mac.x+mac.w)
  if(side==="left")assert.ok(mac.x>win.x+win.w)
  if(side==="top")assert.ok(mac.y>win.y+win.h)
  if(side==="bottom")assert.ok(win.y>mac.y+mac.h)
  const along=horizontal?"h":"w",axis=horizontal?"y":"x"
  assert.ok(Math.abs(win[along]/mac[along]-.7)<1e-6)
  assert.ok(Math.abs(win[axis]-mac[axis]-mac[along]*.3)<1e-6)
 }
})
test("极端比例和小窗口中屏幕仍完整可见",()=>{
 for(const side of ["left","right","top","bottom"]){
  for(const scale of [50,100,160]) for(const offset of [-limit(scale),limit(scale)]){
   const {mac,win}=screens({side,scale,offset},local,{width:1080,height:1920},350,222)
   for(const r of [mac,win]){
    assert.ok(r.x>=0&&r.x+r.w<=350&&r.y>=0&&r.y+r.h<=222)
   }
  }
 }
})
test("拖动可以换边、对齐中心、吸附底边并保留可返回的接缝",()=>{
 const rect={x:200,y:120,w:200,h:100}
 assert.deepEqual(dragTo(rect,100,172,100),{side:"left",offset:0})
 assert.deepEqual(dragTo(rect,500,196,50),{side:"right",offset:25})
 assert.deepEqual(dragTo(rect,300,44,100),{side:"top",offset:0})
 assert.deepEqual(dragTo(rect,345,300,100),{side:"bottom",offset:23})
 assert.equal(limit(50),63)
 assert.equal(limit(160),118)
})
