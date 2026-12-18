const assert = require("node:assert/strict")
const fs = require("node:fs")
const vm = require("node:vm")
const path = require("node:path")
const ui = path.join(__dirname,"../scratch-trainer-probe/ui")
const logic = vm.createContext({})
vm.runInContext(fs.readFileSync(path.join(ui,"TrainingLogic.js"),"utf8").replace(/^\.pragma library\s*/,""),logic)
const root={children:[]}, surface={parent:root,width:1280,height:800,children:[]}
root.children.push(surface)
function waveform(id,y,extra={}) {
    const o={objectName:"RotateableSlipWaveformLabeled_"+id,visible:true,width:1200,height:90,parent:root,
        children:[],mapToItem:(s,x,z)=>({x:x+40,y:z+y}),...extra}
    root.children.push(o);return o
}
const rows=[waveform(4,620),waveform(2,420),waveform(1,220),waveform(3,120)]
let found=logic.findSlots(surface)
assert.deepEqual(Array.from(found.slots,s=>s.id),[3,1,2,4])
assert.equal(found.slots[1].item,rows[2])
assert.equal(found.slots[2].item,rows[1])
assert.equal(logic.sameLayout(found.slots,surface),true)
rows[1].visible=false
assert.equal(logic.findSlots(surface).slots.length,0)
assert.equal(logic.sameLayout(found.slots,surface),false)
rows[1].visible=true
const duplicate=waveform(1,320)
assert.equal(logic.findSlots(surface).slots.length,0);root.children.pop()
const wrong=waveform(1,320,{width:200})
assert.equal(logic.findSlots(surface).slots.length,4);root.children.pop()
const controller={objectName:logic.controllerName,beginDemo(){},children:[],parent:root}
root.children.push(controller)
assert.equal(logic.findController(surface),controller)
root.children.push({...controller})
assert.equal(logic.findController(surface),null);root.children.pop()
logic.registerController(controller)
assert.equal(logic.findController({children:[]}),controller)
logic.unregisterController(controller)
assert.equal(logic.findController({children:[]}),null)
assert.equal(logic.validConfig("Baby Scratch","Beginner",80,4),true)
for(const [b,r] of [[39,4],[181,4],[80,0],[80,17],[NaN,4],[80.5,4]]) assert.equal(logic.validConfig("Baby Scratch","Beginner",b,r),false)
assert.equal(logic.demoProgress(0,120,2).phase,0)
assert.equal(logic.demoProgress(1000,120,2).phase,0.5)
assert.equal(logic.demoProgress(2000,120,2).round,2)
assert.equal(logic.demoProgress(4000,120,2).finished,true)
assert.equal(logic.demoProgress(4000,120,2).round,2)
assert.equal(logic.demoProgress(1000,60,2).phase,0.25)
for(let t=0;t<=1;t+=0.01) for(let lane=1;lane<=2;lane++) {
    assert.ok(logic.target(lane,t)>=0 && logic.target(lane,t)<=1)
    assert.ok(logic.actual(lane,t)>=0 && logic.actual(lane,t)<=1)
}
const panel=fs.readFileSync(path.join(ui,"Panel.qml"),"utf8")
const overlay=fs.readFileSync(path.join(ui,"WaveformSlotProbe.qml"),"utf8")
assert.match(panel,/controller\.beginDemo\(exercises\[selected\],levels\[difficulty\],bpm,rounds,tab\)/)
assert.match(panel,/START TRAINING/)
assert.match(overlay,/Component\.onDestruction: \{[\s\S]*?Logic\.unregisterController\(probe\)[\s\S]*?clearMarks\(\)/)
assert.match(overlay,/if \(attempts >= 8\)/)
assert.match(overlay,/sessionState: "idle"/)
console.log("Pass: config limits, controller lookup, visual slot ordering, ambiguity, hidden rows, demo clock, bounded curves and handoff contract")
