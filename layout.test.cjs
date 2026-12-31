const test = require("node:test")
const assert = require("node:assert/strict")
const {fitView, moveTile, isConnected, resizeTile, editFrom, align, seams} = require("./layout.js")
const row = [{x:0,y:0,w:600,h:340},{x:600,y:0,w:400,h:250}]

test("整边预览覆盖两侧高度和上下宽度，不能越过对角或第三台屏幕",()=>{
 const b={x:640,y:35,w:400,h:250}
 assert.deepEqual(seams([b,row[0]],true),[{x:600,y:0,w:0,h:340},{x:640,y:35,w:0,h:250}])
 assert.deepEqual(seams([row[0],{...b,x:21,y:-250}],true),[{x:21,y:0,w:400,h:0},{x:0,y:0,w:600,h:0}])
 assert.deepEqual(seams([row[0],{...b,y:400}],true),[])
 const three=[...row,{x:1000,y:25,w:400,h:250}]
 assert.deepEqual(seams(three,true),seams(three))
})

test("自由放置、吸附四边和底部对齐，保留负坐标",()=>{
 for(const [x,y,want] of [[-399,2,[-400,0]],[601,89,[600,90]],[100,-249,[100,-250]],[102,338,[100,340]],[745,35,[745,35]]]){
  const next=moveTile(row,1,x,y,7)
  assert.deepEqual([next[1].x,next[1].y],want)
  assert.equal(isConnected(next),true)
 }
 assert.equal(row[1].x,600)
})
test("重叠时寻找最近的空边，完全孤立的对角位置不可保存",()=>{
 const moved=moveTile(row,1,484,44,4)
 assert.equal(moved[1].x,600)
 assert.equal(isConnected([{...row[0]},{...row[1],x:680,y:400}]),false)
 assert.equal(isConnected([{...row[0]},{...row[1],x:220}]),false)
})
test("八台设备和竖屏在窄窗口中完整可见，放大时仍可定位",()=>{
 const boxes=Array.from({length:8},(_,i)=>({x:(i%4-1)*600,y:(Math.floor(i/4)-1)*600,w:i%2?580:310,h:i%2?340:560}))
 for(const [w,h] of [[300,164],[710,366],[1500,640]]){
  const v=fitView(boxes,w,h,1)
  for(const r of v.boxes){
   assert.ok(r.x>=0&&r.x+r.w<=w&&r.y>=0&&r.y+r.h<=h&&r.w>0)
  }
  assert.ok(fitView(boxes,w,h,2).k>v.k)
 }
})
test("物理尺寸缩放、布局重排和恢复不会修改服务端数据",()=>{
 const info={revision:4,rules:{dwell:0,push:4,corner:16,reverse:false},nodes:[{slot:1,speed:100},{slot:2,speed:95}],tiles:row.map((p,i)=>({slot:i+1,place:p}))}
 const edit=editFrom(info)
 edit.places=resizeTile(edit.places,1,{width:1600,height:1000,mmWidth:400,mmHeight:250},120)
 assert.equal(edit.places[1].w,480)
 assert.equal(edit.places[1].h,300)
 assert.equal(edit.speeds[2],95)
 assert.equal(info.tiles[1].place.w,400)
 assert.ok(isConnected(edit.places))
 const moved=align(edit.places,1,0,"top")
 assert.equal(moved[1].y,-300)
 assert.deepEqual(seams(moved),[{x:60,y:0,w:480,h:0}])
 assert.deepEqual(seams(row),[{x:600,y:0,w:0,h:250}])
})
test("大量设备连续拖动也不会叠在一起",()=>{
 let boxes=Array.from({length:8},(_,i)=>({x:i*300,y:0,w:300,h:200}))
 for(let i=0;i<80;i++){
   const next=moveTile(boxes,i%8,(i*83%1900)-500,(i*7%400)-240,8)
   for(const [j,r] of next.entries())for(const q of next.slice(j+1)){
    assert.ok(q.x+q.w<=r.x||r.x+r.w<=q.x||q.y+q.h<=r.y||r.y+r.h<=q.y)
   }
   if(isConnected(next))boxes=next
 }
})
