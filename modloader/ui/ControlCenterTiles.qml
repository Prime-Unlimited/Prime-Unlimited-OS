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
            "tileSource": "file:///data/prime-unlimited/ui/prime_unlimited_mod_loader.svg",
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
