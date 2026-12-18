import QtQuick 2.12
Item {
 id: probe
 anchors.fill: parent
 property var marks: []
 property int attempts: 0
 property string status: "Waiting"
 property real phase: 0
 property bool demoRunning: true
 Timer {
   interval: 50; repeat: true
   running: probe.demoRunning && probe.visible && probe.marks.length===2
   onTriggered: probe.phase=(probe.phase+0.00625)%1
 }
 Component {
   id: marker
   Rectangle {
     id: lane
     property int deck: 0
     property color accent: deck===1 ? "#ed55ba" : "#41d6ee"
     anchors.fill: parent
     z: 99999
     color: "#101419"
     clip: true
     function target(t) {
       var u=(t*4)%1
       return deck===1 ? (u<0.25 || (u>=0.5 && u<0.75) ? 0.88 : 0.12) : 0.5+0.38*Math.sin(t*8*Math.PI)
     }
     function actual(t) {
       var v=target((t+0.985)%1)+0.06*Math.sin(t*38)
       return Math.max(0.04,Math.min(0.96,v))
     }
     Canvas {
       id: plot
       anchors.fill: parent
       anchors.leftMargin: 155
       anchors.rightMargin: 8
       onWidthChanged: requestPaint()
       onHeightChanged: requestPaint()
       Component.onCompleted: requestPaint()
       onPaint: {
         var ctx=getContext("2d"), w=width,h=height
         ctx.clearRect(0,0,w,h)
         ctx.lineWidth=1
         ctx.strokeStyle="#303841"
         for(var i=0;i<=16;i++){
           ctx.beginPath();ctx.moveTo(w*i/16,0);ctx.lineTo(w*i/16,h);ctx.stroke()
         }
         ctx.beginPath();ctx.moveTo(0,h/2);ctx.lineTo(w,h/2);ctx.stroke()
         for(var k=0;k<2;k++){
           ctx.beginPath()
           ctx.strokeStyle=k===0 ? "#a5adb7" : lane.accent
           ctx.lineWidth=k===0 ? 1.5 : 2
           for(var j=0;j<=256;j++){
             var t=j/256, v=k===0?lane.target(t):lane.actual(t)
             var x=t*w,y=4+(1-v)*(h-8)
             if(j===0)ctx.moveTo(x,y);else ctx.lineTo(x,y)
           }
           ctx.stroke()
         }
       }
       Rectangle {
         x: Math.min(parent.width-2,probe.phase*parent.width)
         width: 2; height: parent.height; color: "#ffffff"
       }
     }
     Column {
       x:8; anchors.verticalCenter: parent.verticalCenter; spacing:2
       Text { text: lane.deck===1 ? "CROSSFADER" : "JOGWHEEL"; color: "#eeeeee"; font.pixelSize: 13; font.bold:true }
       Row {
         spacing: 8
         Text { text:"SOLL";color:"#a5adb7";font.pixelSize:10 }
         Text { text:"IST (DEMO)";color:lane.accent;font.pixelSize:10 }
       }
     }
     Rectangle { anchors.bottom:parent.bottom;width:parent.width;height:1;color:"#39434e" }
   }
 }
 function clearMarks(){for(var i=0;i<marks.length;i++) if(marks[i]) marks[i].destroy(); marks=[]}
 function scan(){
   var root=probe, depth=0
   while(root.parent && depth++<64) root=root.parent
   var q=[root], seen=0, slots={}, count=0, candidates=0
   while(q.length && seen++<20000){
     var o=q.pop(); if(!o || o===probe) continue
     var n=String(o.objectName||"")
     if(/^RotateableSlipWaveformLabeled_[1-4]$/.test(n)) candidates++
     if(/^RotateableSlipWaveformLabeled_[1-4]$/.test(n) && o.visible && o.width>1000 && o.height>0){
       var d=Number(n.slice(-1))
       if(d>=1 && d<=4 && !slots[d]){slots[d]=o;count++}
     }
     var c=o.children; if(c) for(var j=c.length-1;j>=0;j--) q.push(c[j])
   }
   clearMarks()
   if(count===4){
     for(var k=1;k<=2;k++){var m=marker.createObject(slots[k],{deck:k});if(m)marks.push(m)}
   }
   attempts++
   status="SCRATCH 0.0.8 DEMO | hits "+candidates+" | slots "+count+"/4 | marks "+marks.length+"/2"
   if(count===4 || attempts>=5) retry.stop()
 }
 Rectangle {
   x:220;y:30;width:590;height:35;color:"#dd202020";border.color:"yellow";z:99999
   Text { anchors.centerIn:parent;color:"yellow";text:probe.status;font.pixelSize:15 }
   MouseArea { anchors.fill:parent;onClicked:{probe.attempts=0;probe.scan();if(probe.marks.length!==2)retry.start()} }
 }
 Timer { id:retry; interval:2000;running:true;repeat:true;onTriggered:probe.scan() }
 Component.onDestruction: clearMarks()
}
