import QtQuick 2.12

Item {
    id: trigger
    anchors.fill: parent
    property string detail: "OS update"
    property bool busy: false

    Rectangle {
        width: 220
        height: 40
        radius: 8
        color: "#e6191d22"
        border.color: trigger.busy ? "#73d6a3" : "#ff541c"
        border.width: 1
        x: 16
        y: 16

        Text {
            anchors.fill: parent
            anchors.leftMargin: 10
            anchors.rightMargin: 10
            horizontalAlignment: Text.AlignHCenter
            verticalAlignment: Text.AlignVCenter
            text: trigger.detail
            color: "white"
            font.pixelSize: 16
            font.bold: true
            elide: Text.ElideRight
        }

        MouseArea {
            anchors.fill: parent
            enabled: !trigger.busy
            onClicked: trigger.openUpdate()
        }
    }

    Loader {
        id: tokenLoader
        width: 0
        height: 0
        visible: false
        clip: true
        active: false
        onStatusChanged: {
            if (tokenLoader.status === Loader.Ready) {
                var token = String(tokenLoader.item && tokenLoader.item.token || "").replace(/\s+/g, "")
                tokenLoader.source = ""
                if (!/^[0-9a-fA-F]{64}$/.test(token)) trigger.finish("Not ready")
                else trigger.postCheck(token)
                return
            }
            if (tokenLoader.status === Loader.Error) trigger.finish("Not ready")
        }
    }

    Timer {
        id: giveUp
        interval: 12000
        onTriggered: trigger.finish("Timed out")
    }

    function openUpdate() {
        if (trigger.busy) return
        trigger.busy = true
        trigger.detail = "Checking"
        giveUp.restart()
        tokenLoader.active = true
        tokenLoader.source = "file:///data/prime-unlimited/os/ui/UpdateNotice.qml"
    }

    function finish(label) {
        giveUp.stop()
        tokenLoader.source = ""
        trigger.busy = false
        trigger.detail = label
    }

    function postCheck(token) {
        var request = new XMLHttpRequest()
        request.timeout = 10000
        request.onreadystatechange = function() {
            if (request.readyState !== XMLHttpRequest.DONE) return
            if (request.status >= 200 && request.status < 300) trigger.finish("Requested")
            else if (request.status === 401 || request.status === 403) trigger.finish("Not ready")
            else trigger.finish("Check failed")
        }
        request.onerror = function() { trigger.finish("Unreachable") }
        request.ontimeout = function() { trigger.finish("Timed out") }
        request.open("POST", "http://127.0.0.1:8100/api/v1/check")
        request.setRequestHeader("Authorization", "Bearer " + token)
        request.send("{}")
    }
}
