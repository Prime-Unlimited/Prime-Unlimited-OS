import QtQuick 2.12

Item {
    id: host
    width: 0
    height: 0

    property Item flow
    property Item panelLoader
    property var modTileObjects: []
    property var systemTileObject: null
    property string currentSignature: ""

    function openPanel(source) {
        if (!panelLoader || !source) return
        panelLoader.source = source + "?" + Date.now()
        panelLoader.active = true
    }

    function ensureSystemTile() {
        if (!flow || systemTileObject) return
        systemTileObject = tileComponent.createObject(flow, {
            "tileId": "prime-unlimited-modloader",
            "tileSource": "data:image/png;base64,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",
            "panelSource": "file:///data/prime-unlimited/ui/ModLoader.qml"
        })
    }

    function clearModTiles() {
        for (var i = 0; i < modTileObjects.length; i++) modTileObjects[i].destroy()
        modTileObjects = []
    }

    function applyTiles(tiles) {
        if (!flow) return
        var signature = JSON.stringify(tiles)
        if (signature === currentSignature) return
        currentSignature = signature
        clearModTiles()
        for (var i = 0; i < tiles.length; i++) {
            var tile = tileComponent.createObject(flow, {
                "tileId": tiles[i].id,
                "tileSource": tiles[i].tile,
                "panelSource": tiles[i].panel
            })
            if (tile) modTileObjects.push(tile)
        }
    }

    function refresh() {
        ensureSystemTile()
        var request = new XMLHttpRequest()
        request.onreadystatechange = function() {
            if (request.readyState !== XMLHttpRequest.DONE) return
            if (request.status !== 200) {
                applyTiles([])
                return
            }
            try {
                applyTiles(JSON.parse(request.responseText).tiles || [])
            } catch (error) {
                applyTiles([])
            }
        }
        request.open("GET", "http://127.0.0.1:8098/api/v1/control-center-tiles")
        request.send()
    }

    onFlowChanged: refresh()
    Component.onDestruction: clearModTiles()

    Timer {
        interval: 2000
        running: true
        repeat: true
        onTriggered: host.refresh()
    }

    Component {
        id: tileComponent
        Rectangle {
            width: 256
            height: 104
            radius: 16
            color: "#20252b"
            clip: true

            property string tileId
            property string tileSource
            property string panelSource

            Image {
                id: artwork
                anchors.fill: parent
                fillMode: Image.Stretch
                source: parent.tileSource
            }
            Text {
                anchors.centerIn: parent
                width: parent.width - 20
                horizontalAlignment: Text.AlignHCenter
                wrapMode: Text.Wrap
                color: "white"
                font.pixelSize: 18
                text: parent.tileId
                visible: artwork.status === Image.Error
            }
            MouseArea {
                anchors.fill: parent
                onClicked: host.openPanel(parent.panelSource)
            }
        }
    }
}
