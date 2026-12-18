.pragma library

var controllerName = "PrimeUnlimitedScratchTrainerSession_0010"
var maxNodes = 20000
var registeredController = null
function registerController(item) { registeredController = item }
function unregisterController(item) { if (registeredController === item) registeredController = null }

function rootOf(item) {
    for (var depth = 0; item && item.parent && depth < 64; ++depth)
        item = item.parent
    return item
}
function walk(root, visit) {
    var queue = [root], visited = 0
    while (queue.length && visited < maxNodes) {
        var item = queue.pop()
        if (!item) continue
        visited++
        if (visit(item) === false) return false
        var children = item.children
        if (children) for (var i = 0; i < children.length; i++) queue.push(children[i])
    }
    return queue.length === 0
}
function findController(item) {
    // Shared QML library is per engine. The tree search is a fallback if the
    // panel and overlay imports were resolved into separate script contexts.
    if (registeredController && typeof registeredController.beginDemo === "function" &&
        String(registeredController.objectName || "") === controllerName) return registeredController
    var matches = []
    var complete = walk(rootOf(item), function(o) {
        if (String(o.objectName || "") === controllerName && typeof o.beginDemo === "function")
            matches.push(o)
    })
    return complete && matches.length === 1 ? matches[0] : null
}
function validConfig(exercise, level, bpm, rounds) {
    return typeof exercise === "string" && exercise.length > 0 && exercise.length <= 64 &&
           typeof level === "string" && level.length > 0 && level.length <= 32 &&
           isFinite(bpm) && Math.floor(bpm) === bpm && bpm >= 40 && bpm <= 180 &&
           isFinite(rounds) && Math.floor(rounds) === rounds && rounds >= 1 && rounds <= 16
}
function bounds(item, surface) {
    if (!item || !item.visible || item.width <= 0 || item.height <= 0 ||
            !item.mapToItem || surface.width <= 0 || surface.height <= 0) return null
    var a = item.mapToItem(surface, 0, 0)
    var b = item.mapToItem(surface, item.width, 0)
    var c = item.mapToItem(surface, 0, item.height)
    var d = item.mapToItem(surface, item.width, item.height)
    var x = Math.min(a.x,b.x,c.x,d.x), y = Math.min(a.y,b.y,c.y,d.y)
    var right = Math.max(a.x,b.x,c.x,d.x), bottom = Math.max(a.y,b.y,c.y,d.y)
    if (!isFinite(x+y+right+bottom) || right-x < surface.width*0.60 || bottom-y < 10 ||
            x < -5 || right > surface.width+5 || y < -5 || bottom > surface.height+5) return null
    return {x:x,y:y,right:right,bottom:bottom}
}
function findSlots(surface) {
    var candidates = [], hits = 0, counts = {}
    var complete = walk(rootOf(surface), function(o) {
        var m = /^RotateableSlipWaveformLabeled_([1-4])$/.exec(String(o.objectName || ""))
        if (!m) return
        hits++
        var rect = bounds(o, surface)
        if (!rect) return
        var id = Number(m[1])
        counts[id] = (counts[id] || 0) + 1
        candidates.push({item:o,id:id,rect:rect})
    })
    if (!complete || candidates.length !== 4)
        return {slots:[],hits:hits,reason:"visible candidates "+candidates.length+"/4"}
    for (var i=1;i<=4;i++) if (counts[i] !== 1)
        return {slots:[],hits:hits,reason:"ambiguous deck mapping"}
    candidates.sort(function(a,b){return a.rect.y-b.rect.y})
    for (var j=1;j<4;j++) if (candidates[j].rect.y < candidates[j-1].rect.bottom-2)
        return {slots:[],hits:hits,reason:"waveform rows overlap"}
    return {slots:candidates,hits:hits,reason:"four rows"}
}
function sameLayout(slots,surface) {
    if (slots.length !== 4) return false
    var previous = null
    for (var i=0;i<4;i++) {
        var r = bounds(slots[i].item,surface)
        if (!r || (previous && r.y < previous.bottom-2)) return false
        previous = r
    }
    return true
}
function demoProgress(elapsed,bpm,rounds) {
    var loopMs = 240000 / bpm // four beats per demo round
    var duration = loopMs * rounds
    var bounded = Math.max(0, Math.min(duration,elapsed))
    var finished = bounded >= duration
    return {finished:finished,round:Math.min(rounds,Math.floor(bounded/loopMs)+1),
            phase:finished?1:(bounded%loopMs)/loopMs}
}
function target(lane,t) {
    var u = ((t*4)%1+1)%1
    return lane===1 ? (u<0.25 || (u>=0.5 && u<0.75) ? 0.88 : 0.12) :
                      0.5+0.38*Math.sin(t*8*Math.PI)
}
function actual(lane,t) {
    return Math.max(0.04,Math.min(0.96,target(lane,(t+0.985)%1)+0.06*Math.sin(t*38)))
}
