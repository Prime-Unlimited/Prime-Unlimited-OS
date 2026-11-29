import QtQuick 2.12

Item {
    id: notice
    width: 420
    height: panel.height
    anchors.right: parent.right
    anchors.top: parent.top
    anchors.margins: 16
    property string token: "__PRIME_OS_AUTH_TOKEN__"
    property string installed: ""
    property string available: ""
    property string notes: ""
    property string message: ""
    property bool restartPending: false
    property bool busy: false

    Rectangle {
        id: panel
        width: parent.width
        height: body.height + actions.height + 28
        radius: 12
        color: "#191c20"
        border.color: "#ff541c"
        border.width: 2

        Column {
            id: body
            x: 14
            y: 12
            width: parent.width - 28
            spacing: 6
            Text {
                width: parent.width
                color: "#f4f2ee"
                font.pixelSize: 16
                font.bold: true
                wrapMode: Text.WordWrap
                text: "Prime Unlimited OS " + (notice.available || "?") + " ist verfügbar. Installiert ist " + (notice.installed || "?") + "."
            }
            Text {
                width: parent.width
                color: "#d5d8de"
                font.pixelSize: 13
                wrapMode: Text.WordWrap
                maximumLineCount: 6
                elide: Text.ElideRight
                text: notice.notes
            }
            Text {
                width: parent.width
                color: "#ff541c"
                font.pixelSize: 13
                wrapMode: Text.WordWrap
                visible: notice.message !== ""
                text: notice.message
            }
        }

        Row {
            id: actions
            anchors.top: body.bottom
            anchors.topMargin: 10
            anchors.right: parent.right
            anchors.rightMargin: 14
            spacing: 8
            Rectangle {
                width: 110
                height: 36
                radius: 8
                color: "#33373c"
                Text { anchors.centerIn: parent; color: "white"; font.pixelSize: 13; text: "Später" }
                MouseArea { anchors.fill: parent; enabled: !notice.busy; onClicked: notice.post("/api/v1/later") }
            }
            Rectangle {
                width: 150
                height: 36
                radius: 8
                visible: !notice.restartPending
                color: "#ff541c"
                Text { anchors.centerIn: parent; color: "white"; font.pixelSize: 13; text: "Installieren" }
                MouseArea { anchors.fill: parent; enabled: !notice.busy; onClicked: notice.post("/api/v1/install") }
            }
            Rectangle {
                width: 210
                height: 36
                radius: 8
                visible: notice.restartPending
                color: "#8d2d21"
                Text {
                    anchors.centerIn: parent
                    width: parent.width - 8
                    horizontalAlignment: Text.AlignHCenter
                    color: "white"
                    font.pixelSize: 11
                    text: "Engine-Start vormerken"
                }
                MouseArea { anchors.fill: parent; enabled: !notice.busy; onClicked: notice.post("/api/v1/restart-accept") }
            }
        }
    }

    Timer {
        interval: 3000
        repeat: true
        running: true
        triggeredOnStart: true
        onTriggered: notice.refresh()
    }

    function refresh() {
        var request = new XMLHttpRequest()
        request.timeout = 2000
        request.onreadystatechange = function() {
            if (request.readyState !== XMLHttpRequest.DONE || request.status !== 200) return
            try {
                var payload = JSON.parse(request.responseText)
                notice.installed = payload.installed || ""
                notice.available = payload.available || ""
                notice.restartPending = payload.restartPending === true
                if (payload.error) notice.message = payload.error
                else if (notice.restartPending) notice.message = "Installiert. Die neue Runtime gilt nach einem Engine-Start. Der Start wird nicht automatisch ausgeführt."
            } catch (e) {}
        }
        request.open("GET", "http://127.0.0.1:8100/api/v1/status")
        request.send()
        var notesRequest = new XMLHttpRequest()
        notesRequest.timeout = 2000
        notesRequest.onreadystatechange = function() {
            if (notesRequest.readyState !== XMLHttpRequest.DONE || notesRequest.status !== 200) return
            try {
                var payload = JSON.parse(notesRequest.responseText)
                notice.notes = String(payload.notes || "").substring(0, 800)
            } catch (e) {}
        }
        notesRequest.open("GET", "http://127.0.0.1:8100/api/v1/notes")
        notesRequest.send()
    }

    function post(path) {
        if (notice.busy) return
        notice.busy = true
        var request = new XMLHttpRequest()
        request.timeout = 20000
        request.onreadystatechange = function() {
            if (request.readyState !== XMLHttpRequest.DONE) return
            notice.busy = false
            notice.refresh()
        }
        request.onerror = function() { notice.busy = false; notice.refresh() }
        request.open("POST", "http://127.0.0.1:8100" + path)
        request.setRequestHeader("Authorization", "Bearer " + notice.token)
        request.send("{}")
    }
}
