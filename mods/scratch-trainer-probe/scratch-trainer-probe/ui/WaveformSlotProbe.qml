import QtQuick 2.12
Item {
 id: probe
 anchors.fill: parent
 property string report: "Waiting for scan"
 property var marks: []
 Component { id: marker; Rectangle { color: "transparent"; border.color: "magenta"; border.width: 3; z: 99999 } }
 function scan() {
   var root=probe, depth=0
   while(root.parent && depth<64){root=root.parent;depth++}
   var queue=[root], seen=0, hits=[], named=0
   while(queue.length && seen<20000){
     var o=queue.pop(); if(!o || o===probe) continue; seen++
     var n=String(o.objectName||""), t=String(o)
     if(n) named++
     if(/waveform|slipwave/i.test(n+" "+t) && o.visible && o.width>0 && o.height>0){
       var pt=o.mapToItem(probe,0,0)
       hits.push(n+" "+t.split("(")[0]+" d="+o.deckIndex+" @"+Math.round(pt.x)+","+Math.round(pt.y)+" "+Math.round(o.width)+"x"+Math.round(o.height))
     }
     var c=o.children; if(c) for(var j=c.length-1;j>=0;j--) queue.push(c[j])
   }
   report="SCRATCH 0.0.2 | nodes "+seen+" named "+named+" depth "+depth+" | hits "+hits.length+"\n"+hits.slice(0,12).join("\n")
   console.log(report)
 }
 Rectangle {
   x: 8; y: 65; width: Math.min(probe.width-16,1100); height: Math.min(probe.height-80,info.implicitHeight+16)
   color: "#e6202020"; border.color: "yellow"; z: 99999
   Text { id: info; anchors.fill: parent; anchors.margins: 8; color: "yellow"; font.pixelSize: 15; wrapMode: Text.WrapAnywhere; text: probe.report }
   MouseArea { anchors.fill: parent; onClicked: probe.scan() }
 }
 Timer { interval: 1800; running: true; repeat: false; onTriggered: probe.scan() }
}
