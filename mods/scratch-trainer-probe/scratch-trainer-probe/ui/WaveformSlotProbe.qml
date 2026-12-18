import QtQuick 2.12
import "TrainingLogic.js" as Logic

Item {
    id: probe
    anchors.fill: parent
    objectName: Logic.controllerName
    property string sessionState: "idle"
    property bool hasConfig: false
    property var config: ({exercise:"Baby Scratch",level:"Beginner",bpm:80,rounds:4})
    property var waitForHidden: null
    property var slots: []
    property var marks: []
    property real phase: 0
    property int roundNumber: 1
    property double requestedAt: 0
    property double demoStarted: 0
    property int attempts: 0
    property string message: ""
    property bool sessionActive: sessionState === "waiting" || sessionState === "running"

    function beginDemo(exercise,level,bpm,rounds,controlCenterItem) {
        if (sessionActive || !Logic.validConfig(exercise,level,bpm,rounds)) return false
        clearMarks()
        dismiss.stop()
        config = {exercise:exercise,level:level,bpm:bpm,rounds:rounds}
        hasConfig = true
        waitForHidden = controlCenterItem || null
        requestedAt = Date.now()
        attempts = 0
        phase = 0
        roundNumber = 1
        message = "DEMO | Close Control Center; choose four waveform rows"
        sessionState = "waiting"
        return true
    }
    function clearMarks() {
        for (var i=0;i<marks.length;i++) {
            try { if (marks[i]) marks[i].destroy() } catch (e) {}
        }
        marks = []
        slots = []
    }
    function stopDemo(reason) {
        clearMarks()
        waitForHidden = null
        message = reason || "Demo stopped | No score recorded"
        sessionState = "notice"
        dismiss.restart()
    }
    function discover() {
        if (Date.now()-requestedAt > 30000) {
            stopDemo("No four-row layout found | Reopen Scratch Trainer to retry")
            return
        }
        // The panel's Loader closes only the panel, not the native Control Center.
        // Wait for that tab to become hidden/destroyed before drawing or starting time.
        try { if (waitForHidden && waitForHidden.visible) return } catch (e) {}
        waitForHidden = null
        if (!probe.visible) return
        attempts++
        var result
        try { result = Logic.findSlots(probe) } catch (e) { stopDemo("Waveform discovery failed"); return }
        message = "DEMO | "+result.reason+" | hits "+result.hits+" | STOP to cancel"
        if (result.slots.length !== 4) {
            if (attempts >= 8) stopDemo("No stable four-row layout | "+result.reason)
            return
        }
        slots = result.slots
        var created = []
        try {
            for (var k=1;k<=2;k++) {
                // Slots are visual rows, not assumed deck IDs. Keep QObject ownership
                // with this overlay and only set the visual parent to the native item.
                var mark = marker.createObject(probe,{laneNumber:k,deckId:slots[k].id})
                if (!mark) throw new Error("could not create lane")
                created.push(mark)
                mark.parent = slots[k].item
            }
        } catch (e) {
            marks = created
            stopDemo("Could not attach both demo lanes")
            return
        }
        marks = created
        phase = 0
        roundNumber = 1
        demoStarted = Date.now()
        sessionState = "running"
        console.log("ScratchTrainer 0.0.10 rows",slots.map(function(s){return s.id}).join(","),
                    "middle",slots[1].id,slots[2].id)
    }
    Timer {
        interval: 1000; repeat: true; running: probe.sessionState === "waiting"
        onTriggered: probe.discover()
    }
    Timer {
        interval: 50; repeat: true; running: probe.sessionState === "running"
        onTriggered: {
            var stable = false
            try { stable = probe.visible && probe.marks.length === 2 &&
                probe.marks[0] && probe.marks[1] &&
                probe.marks[0].parent === probe.slots[1].item &&
                probe.marks[1].parent === probe.slots[2].item &&
                Logic.sameLayout(probe.slots,probe) } catch (e) {}
            if (!stable) {
                probe.stopDemo("Layout changed | Native waveforms restored")
                return
            }
            var p = Logic.demoProgress(Date.now()-probe.demoStarted,probe.config.bpm,probe.config.rounds)
            probe.phase = p.phase
            probe.roundNumber = p.round
            if (p.finished) probe.stopDemo("Demo finished | No score recorded")
        }
    }
    Timer { id: dismiss; interval: 7000; repeat: false; onTriggered: { probe.sessionState="idle"; probe.message="" } }
    Component {
        id: marker
        Rectangle {
            id: lane
            property int laneNumber: 1
            property int deckId: -1
            property color accent: laneNumber===1 ? "#ed55ba" : "#41d6ee"
            anchors.fill: parent
            z: 99999
            clip: true
            color: "#101419"
            Canvas {
                id: plot
                anchors.fill: parent
                anchors.leftMargin: Math.min(155,parent.width*0.22)
                anchors.rightMargin: 8
                property real phase: probe.phase
                onPhaseChanged: requestPaint()
                onWidthChanged: requestPaint()
                onHeightChanged: requestPaint()
                Component.onCompleted: requestPaint()
                onPaint: {
                    var ctx=getContext("2d"),w=width,h=height
                    if (w<=0 || h<=0) return
                    ctx.clearRect(0,0,w,h)
                    ctx.lineWidth=1; ctx.strokeStyle="#303841"
                    for(var i=0;i<=16;i++) {
                        ctx.beginPath();ctx.moveTo(w*i/16,0);ctx.lineTo(w*i/16,h);ctx.stroke()
                    }
                    ctx.beginPath();ctx.moveTo(0,h/2);ctx.lineTo(w,h/2);ctx.stroke()
                    for(var k=0;k<2;k++) {
                        var end=k===0?1:phase
                        if(end<=0)continue
                        ctx.beginPath()
                        ctx.strokeStyle=k===0?"#a5adb7":lane.accent
                        ctx.lineWidth=k===0?1.5:2
                        var samples=Math.max(1,Math.ceil(end*128))
                        for(var j=0;j<=samples;j++) {
                            var t=end*j/samples
                            var v=k===0?Logic.target(lane.laneNumber,t):Logic.actual(lane.laneNumber,t)
                            var x=t*w,y=4+(1-v)*(h-8)
                            if(j===0)ctx.moveTo(x,y);else ctx.lineTo(x,y)
                        }
                        ctx.stroke()
                    }
                }
                Rectangle { x:Math.min(parent.width-2,plot.phase*parent.width);width:2;height:parent.height;color:"white" }
            }
            Column {
                x:8;anchors.verticalCenter:parent.verticalCenter;spacing:2
                Text { text:lane.laneNumber===1?"CROSSFADER":"JOGWHEEL";color:"#eeeeee";font.pixelSize:13;font.bold:true }
                Text { text:"TARGET / DEMO INPUT";color:lane.accent;font.pixelSize:10 }
                Text { text:"Row "+(lane.laneNumber+1)+" | ID "+lane.deckId;color:"#a5adb7";font.pixelSize:10 }
            }
        }
    }
    Rectangle {
        id: banner
        visible: probe.sessionState !== "idle"
        anchors.horizontalCenter: parent.horizontalCenter
        y: 8
        width: Math.min(parent.width-16, 850)
        height: 44
        z: 999999
        color: "#eb20252c"
        radius:4
        border.color:"#ff5a1f"
        Text {
            anchors.left:parent.left;anchors.leftMargin:10
            anchors.right:stopButton.visible?stopButton.left:parent.right;anchors.rightMargin:8
            anchors.verticalCenter:parent.verticalCenter
            text: probe.sessionState==="running" ?
                      "DEMO | "+probe.config.exercise+" | "+probe.config.level+" | "+probe.config.bpm+" BPM | "+probe.roundNumber+"/"+probe.config.rounds+" | Synthetic input" :
                      probe.message
            color:"#ffffff";font.pixelSize:15;elide:Text.ElideRight
        }
        Rectangle {
            id: stopButton
            visible:probe.sessionActive
            anchors.right:parent.right;anchors.rightMargin:4;anchors.verticalCenter:parent.verticalCenter
            width:90;height:36;radius:4;color:"#ff5a1f"
            Text { anchors.centerIn:parent;text:"STOP";color:"#101419";font.bold:true;font.pixelSize:17 }
            MouseArea { anchors.fill:parent;onClicked:probe.stopDemo() }
        }
    }
    Component.onCompleted: Logic.registerController(probe)
    Component.onDestruction: {
        Logic.unregisterController(probe)
        clearMarks()
    }
}
