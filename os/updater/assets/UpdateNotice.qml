import QtQuick 2.12

Item {
    id: notice
    anchors.fill: parent
    property string token: "__PRIME_OS_AUTH_TOKEN__"
    property string installed: ""
    property string available: ""
    property string notes: ""
    property string message: ""
    property string phase: ""
    property int progress: 0
    property bool updateAvailable: true
    property bool restartPending: false
    property bool busy: false
    property bool completed: !updateAvailable && installed !== "" && installed === available

    Rectangle { anchors.fill: parent; color: "#99000000" }
    MouseArea { anchors.fill: parent }

    Rectangle {
        width: Math.min(parent.width - 48, 560)
        height: 360
        anchors.centerIn: parent
        radius: 10
        color: "#20262d"
        border.color: "#58616a"
        border.width: 1

        Text {
            x: 24; y: 22; width: parent.width - 48
            horizontalAlignment: Text.AlignHCenter
            color: "#f4f6f8"; font.pixelSize: 25; font.weight: Font.DemiBold
            text: notice.completed ? "PRIME UNLIMITED OS AKTUALISIERT" : (notice.busy ? "PRIME UNLIMITED OS WIRD AKTUALISIERT" : "PRIME UNLIMITED OS UPDATE")
        }
        Text {
            x: 24; y: 66; width: parent.width - 48
            horizontalAlignment: Text.AlignHCenter
            color: "#d9dee3"; font.pixelSize: 18; wrapMode: Text.WordWrap
            text: notice.completed ? ("Version " + notice.installed + " wurde erfolgreich installiert.") : ("Version " + (notice.available || "?") + " ist verfügbar. Installiert ist " + (notice.installed || "?") + ".")
        }
        Text {
            x: 24; y: 108; width: parent.width - 48; height: 70
            visible: !notice.busy && !notice.completed
            horizontalAlignment: Text.AlignHCenter
            color: "#b9c1c8"; font.pixelSize: 14; wrapMode: Text.WordWrap
            maximumLineCount: 4; elide: Text.ElideRight
            text: notice.notes
        }
        Text {
            x: 24; y: 174; width: parent.width - 48
            visible: notice.busy || notice.completed
            horizontalAlignment: Text.AlignHCenter
            color: notice.completed ? "#73d6a3" : "#f4f2ee"; font.pixelSize: 18; font.bold: true
            text: notice.completed ? "Installation abgeschlossen" : (notice.phase || "Update wird vorbereitet")
        }
        Rectangle {
            x: 24; y: 218; width: parent.width - 48; height: 22; radius: 11
            visible: notice.busy || notice.completed
            color: "#3a3f45"
            Rectangle {
                height: parent.height; radius: 11
                color: notice.completed ? "#56c596" : "#ff541c"
                width: parent.width * Math.max(0, Math.min(100, notice.completed ? 100 : notice.progress)) / 100
            }
        }
        Text {
            x: 24; y: 248; width: parent.width - 48
            visible: notice.busy || notice.completed
            horizontalAlignment: Text.AlignHCenter
            color: "white"; font.pixelSize: 18; font.bold: true
            text: (notice.completed ? 100 : Math.max(0, Math.min(100, notice.progress))) + "%"
        }
        Text {
            x: 24; y: 280; width: parent.width - 48
            visible: notice.message !== ""
            horizontalAlignment: Text.AlignHCenter
            color: "#ff9b78"; font.pixelSize: 14; wrapMode: Text.WordWrap
            text: notice.message
        }
        Row {
            anchors.horizontalCenter: parent.horizontalCenter
            y: 300; spacing: 12
            Rectangle {
                visible: !notice.busy && !notice.completed
                width: 160; height: 42; radius: 8; color: "#33373c"
                Text { anchors.centerIn: parent; color: "white"; font.bold: true; text: "SPÄTER" }
                MouseArea { anchors.fill: parent; onClicked: notice.post("/api/v1/later") }
            }
            Rectangle {
                visible: !notice.busy && !notice.completed && !notice.restartPending
                width: 200; height: 42; radius: 8; color: "#ff541c"
                Text { anchors.centerIn: parent; color: "white"; font.bold: true; text: "JETZT INSTALLIEREN" }
                MouseArea { anchors.fill: parent; onClicked: notice.post("/api/v1/install") }
            }
            Rectangle {
                visible: notice.completed
                width: 190; height: 42; radius: 8; color: "#56a97f"
                Text { anchors.centerIn: parent; color: "white"; font.bold: true; text: "SCHLIESSEN" }
                MouseArea { anchors.fill: parent; onClicked: notice.post("/api/v1/dismiss") }
            }
        }
    }

    Timer { interval: 500; repeat: true; running: notice.busy; onTriggered: notice.refreshStatus() }
    Timer { interval: 3000; repeat: true; running: !notice.busy; triggeredOnStart: true; onTriggered: notice.refresh() }

    function applyStatus(payload) {
        notice.installed = payload.installed || ""
        notice.available = payload.available || notice.available
        notice.updateAvailable = payload.updateAvailable === true
        notice.restartPending = payload.restartPending === true
        notice.busy = payload.busy === true
        notice.phase = payload.phase || ""
        notice.progress = Number(payload.progress || 0)
        notice.message = payload.error || ""
    }

    function refreshStatus() {
        var request = new XMLHttpRequest(); request.timeout = 2000
        request.onreadystatechange = function() {
            if (request.readyState !== XMLHttpRequest.DONE || request.status !== 200) return
            try { notice.applyStatus(JSON.parse(request.responseText)) } catch (e) {}
        }
        request.open("GET", "http://127.0.0.1:8100/api/v1/status"); request.send()
    }

    function refresh() {
        notice.refreshStatus()
        var request = new XMLHttpRequest(); request.timeout = 2000
        request.onreadystatechange = function() {
            if (request.readyState !== XMLHttpRequest.DONE || request.status !== 200) return
            try { notice.notes = String(JSON.parse(request.responseText).notes || "").substring(0, 800) } catch (e) {}
        }
        request.open("GET", "http://127.0.0.1:8100/api/v1/notes"); request.send()
    }

    function post(path) {
        if (notice.busy) return
        if (path === "/api/v1/install") { notice.busy = true; notice.phase = "Update wird vorbereitet"; notice.progress = 5; notice.message = "" }
        var request = new XMLHttpRequest(); request.timeout = 150000
        request.onreadystatechange = function() {
            if (request.readyState !== XMLHttpRequest.DONE) return
            if (request.status >= 200 && request.status < 300) {
                try { notice.applyStatus(JSON.parse(request.responseText)) } catch (e) { notice.refreshStatus() }
            } else {
                notice.busy = false
                try { notice.message = JSON.parse(request.responseText).error || "Update fehlgeschlagen" } catch (e) { notice.message = "Update fehlgeschlagen" }
            }
        }
        request.onerror = function() { notice.busy = false; notice.message = "OS-Updater nicht erreichbar" }
        request.ontimeout = function() { notice.busy = false; notice.message = "Update-Zeitüberschreitung"; notice.refreshStatus() }
        request.open("POST", "http://127.0.0.1:8100" + path)
        request.setRequestHeader("Authorization", "Bearer " + notice.token)
        request.send("{}")
    }
}
