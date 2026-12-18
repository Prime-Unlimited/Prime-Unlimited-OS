import QtQuick 2.12
Item {
    id: probe
    anchors.fill: parent
    property var markers: []
    Component {
        id: marker
        Rectangle {
            property int index: -1
            anchors.fill: parent
            z: 10000
            color: index === 1 ? "#ff00ff" : "#00ffff"
            Text {
                anchors.centerIn: parent
                width: parent.width
                wrapMode: Text.Wrap
                horizontalAlignment: Text.AlignHCenter
                color: "black"
                font.bold: true
                text: (parent.index === 1 ? "CROSSFADER TEST" : "JOGWHEEL TEST") + "\ndeckIndex: " + parent.index
            }
        }
    }
    function clearMarkers() {
        for (var i = 0; i < markers.length; ++i)
            if (markers[i]) markers[i].destroy()
        markers = []
    }
    function scan() {
        var root = probe
        for (var depth = 0; root.parent && depth < 64; ++depth) root = root.parent
        var queue = [root], found = [], seen = 0
        while (queue.length && seen++ < 12000) {
            var item = queue.pop()
            if (!item || item === probe) continue
            var name = String(item.objectName || "")
            if (/^RotateableSlipWaveform(?:Labeled)?_/.test(name) && item.visible && item.width > 0 && item.height > 0) {
                var idx = Number(item.deckIndex)
                console.log("ScratchProbe waveform", name, idx, item.width, item.height)
                if (idx === 1 || idx === 2) found.push(item)
            }
            var children = item.children
            if (children) for (var j = 0; j < children.length; ++j) queue.push(children[j])
        }
        clearMarkers()
        for (var k = 0; k < found.length; ++k) {
            var m = marker.createObject(probe, {index: Number(found[k].deckIndex)})
            if (m) { m.parent = found[k]; markers.push(m) }
        }
        console.log("ScratchProbe markers", markers.length, "visited", seen)
    }
    Timer { interval: 1500; running: true; repeat: false; onTriggered: probe.scan() }
    Component.onDestruction: clearMarkers()
    Rectangle { x: 220; y: 30; width: 280; height: 45; z: 99999; color: "yellow"; Text { anchors.centerIn: parent; text: "SCRATCH PROBE ACTIVE"; color: "black" } }
}
