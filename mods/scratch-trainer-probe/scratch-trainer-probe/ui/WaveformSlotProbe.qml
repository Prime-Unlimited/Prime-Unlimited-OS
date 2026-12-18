import QtQuick 2.12
Item {
 id: probe
 anchors.fill: parent
 property var marks: []
 property string status: "Waiting"
 Component {
   id: marker
   Rectangle {
     property int deck: 0
     anchors.fill: parent
     z: 99999
     color: deck===1 ? "#ff00ff" : "#00ffff"
     Text { anchors.centerIn: parent; color: "black"; font.pixelSize: 20; font.bold: true; text: parent.deck===1 ? "CROSSFADER TEST" : "JOGWHEEL TEST" }
   }
 }
 function clearMarks(){for(var i=0;i<marks.length;i++) if(marks[i]) marks[i].destroy(); marks=[]}
 function scan(){
   var root=probe, depth=0
   while(root.parent && depth++<64) root=root.parent
   var q=[root], seen=0, slots={}, count=0
   while(q.length && seen++<20000){
     var o=q.pop(); if(!o || o===probe) continue
     var n=String(o.objectName||"")
     if(/^RotateableSlipWaveformLabeled_[1-4]$/.test(n) && o.visible && o.width>probe.width*0.8 && o.height>0){
       var d=Number(o.deckIndex)
       if(d>=1 && d<=4 && !slots[d]){slots[d]=o;count++}
     }
     var c=o.children; if(c) for(var j=0;j<c.length;j++) q.push(c[j])
   }
   clearMarks()
   if(count===4){
     for(var k=1;k<=2;k++){var m=marker.createObject(slots[k],{deck:k});if(m)marks.push(m)}
   }
   status="SCRATCH 0.0.6 | slots "+count+"/4 | markers "+marks.length+"/2"
 }
 Rectangle {
   x:220;y:30;width:420;height:35;color:"#dd202020";border.color:"yellow";z:99999
   Text { anchors.centerIn:parent;color:"yellow";text:probe.status;font.pixelSize:15 }
   MouseArea { anchors.fill:parent;onClicked:probe.scan() }
 }
 Timer { interval:1800;running:true;repeat:false;onTriggered:probe.scan() }
 Component.onDestruction: clearMarks()
}
