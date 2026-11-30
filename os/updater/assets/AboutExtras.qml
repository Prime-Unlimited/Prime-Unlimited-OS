import QtQuick 2.12
import EngineOS.UI.Style 1.0

Item {
    id: about
    width: parent ? parent.width : 360
    height: 52
    property string token: "__PRIME_OS_AUTH_TOKEN__"
    property string label: "Nach Update suchen"
    property string detail: ""
    property string available: ""
    property bool offline: false
    property bool updateAvailable: false
    property bool restartPending: false
    property bool busy: false
    property bool showActions: updateAvailable || restartPending

    Rectangle {
        anchors.fill: parent
        color: "#343941"
    }

    Text {
        anchors.left: parent.left
        anchors.leftMargin: 16
        anchors.right: about.showActions ? actions.left : parent.right
        anchors.rightMargin: 8
        anchors.verticalCenter: parent.verticalCenter
        color: Style.font01Color
        font.pixelSize: 16
        elide: Text.ElideRight
        text: about.detail !== "" ? about.detail : about.label
    }

    Row {
        id: actions
        anchors.right: parent.right
        anchors.rightMargin: 8
        anchors.verticalCenter: parent.verticalCenter
        spacing: 6
        visible: about.showActions
        width: about.showActions ? implicitWidth : 0

        Rectangle {
            width: 72
            height: 28
            radius: 6
            visible: about.updateAvailable && !about.restartPending
            color: "#33373c"
            Text { anchors.centerIn: parent; color: Style.font01Color; font.pixelSize: 13; text: "Später" }
            MouseArea { anchors.fill: parent; enabled: !about.busy; onClicked: about.post("/api/v1/later") }
        }
        Rectangle {
            width: 108
            height: 28
            radius: 6
            visible: about.updateAvailable && !about.restartPending
            color: "#ff541c"
            Text { anchors.centerIn: parent; color: "white"; font.pixelSize: 13; text: "Installieren" }
            MouseArea { anchors.fill: parent; enabled: !about.busy; onClicked: about.post("/api/v1/install") }
        }
        Rectangle {
            width: 96
            height: 28
            radius: 6
            visible: about.restartPending
            color: "#8d2d21"
            Text { anchors.centerIn: parent; color: "white"; font.pixelSize: 13; text: "Vormerken" }
            MouseArea { anchors.fill: parent; enabled: !about.busy; onClicked: about.post("/api/v1/restart-accept") }
        }
    }

    MouseArea {
        anchors.left: parent.left
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        anchors.right: about.showActions ? actions.left : parent.right
        onClicked: about.check()
    }

    function applyStatus(payload) {
        var installed = payload.installed || "?"
        about.available = payload.available || ""
        about.offline = payload.offline === true
        about.restartPending = payload.restartPending === true
        about.updateAvailable = !about.offline && !about.restartPending && payload.updateAvailable === true && about.available !== ""
        if (about.offline) {
            about.detail = "OS " + installed + "  ·  keine Prüfung"
            return
        }
        if (payload.error) {
            about.detail = "OS " + installed + "  ·  " + payload.error
            return
        }
        if (about.restartPending) {
            about.detail = "OS " + installed + "  ·  Start bleibt manuell"
            return
        }
        if (about.updateAvailable) {
            about.detail = "OS " + installed + "  ·  " + about.available + " verfügbar"
            return
        }
        about.detail = "OS " + installed + "  ·  aktuell"
    }

    function status() {
        var request = new XMLHttpRequest()
        request.timeout = 2000
        request.onreadystatechange = function() {
            if (request.readyState !== XMLHttpRequest.DONE) return
            if (request.status !== 200) {
                about.detail = "OS-Updater nicht erreichbar"
                about.updateAvailable = false
                return
            }
            try { about.applyStatus(JSON.parse(request.responseText)) }
            catch (e) { about.detail = "OS-Updater nicht erreichbar" }
        }
        request.open("GET", "http://127.0.0.1:8100/api/v1/status")
        request.send()
    }

    function check() {
        if (about.busy) return
        about.detail = "OS-Prüfung läuft"
        about.post("/api/v1/check")
    }

    function post(path) {
        if (about.busy) return
        about.busy = true
        var request = new XMLHttpRequest()
        request.timeout = 20000
        request.onreadystatechange = function() {
            if (request.readyState !== XMLHttpRequest.DONE) return
            about.busy = false
            about.status()
        }
        request.onerror = function() { about.busy = false; about.status() }
        request.ontimeout = function() { about.busy = false; about.status() }
        request.open("POST", "http://127.0.0.1:8100" + path)
        request.setRequestHeader("Authorization", "Bearer " + about.token)
        request.send("{}")
    }

    Component.onCompleted: status()
}
