import QtQuick 2.12

Item {
    id: trigger
    anchors.fill: parent
    property string detail: "OS-Update"
    property bool busy: false

    Rectangle {
        width: 168
        height: 40
        radius: 8
        color: "#e6191d22"
        border.color: trigger.busy ? "#73d6a3" : "#ff541c"
        border.width: 1
        x: 16
        y: 16

        Text {
            anchors.centerIn: parent
            text: trigger.detail
            color: "white"
            font.pixelSize: 16
            font.bold: true
        }

        MouseArea {
            anchors.fill: parent
            enabled: !trigger.busy
            onClicked: trigger.openUpdate()
        }
    }

    function openUpdate() {
        if (trigger.busy) return
        trigger.busy = true
        trigger.detail = "Prüfung läuft"
        var tokenRequest = new XMLHttpRequest()
        tokenRequest.timeout = 4000
        tokenRequest.onreadystatechange = function() {
            if (tokenRequest.readyState !== XMLHttpRequest.DONE) return
            var token = String(tokenRequest.responseText || "").replace(/\s+/g, "")
            if (token.length !== 64) {
                trigger.busy = false
                trigger.detail = "Updater nicht bereit"
                return
            }
            trigger.postCheck(token)
        }
        tokenRequest.onerror = function() { trigger.busy = false; trigger.detail = "Updater nicht bereit" }
        tokenRequest.ontimeout = function() { trigger.busy = false; trigger.detail = "Updater nicht bereit" }
        tokenRequest.open("GET", "file:///data/prime-unlimited/os/auth.token")
        tokenRequest.send()
    }

    function postCheck(token) {
        var request = new XMLHttpRequest()
        request.timeout = 20000
        request.onreadystatechange = function() {
            if (request.readyState !== XMLHttpRequest.DONE) return
            trigger.busy = false
            if (request.status >= 200 && request.status < 300) trigger.detail = "Dialog angefordert"
            else trigger.detail = "Prüfung fehlgeschlagen"
        }
        request.onerror = function() { trigger.busy = false; trigger.detail = "Updater nicht erreichbar" }
        request.ontimeout = function() { trigger.busy = false; trigger.detail = "Prüfung zu langsam" }
        request.open("POST", "http://127.0.0.1:8100/api/v1/check")
        request.setRequestHeader("Authorization", "Bearer " + token)
        request.send("{}")
    }
}
