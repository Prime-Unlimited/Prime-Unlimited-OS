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

    Rectangle { anchors.fill: parent; color: "#d9101215" }

    Rectangle {
        width: 650
        height: 390
        anchors.centerIn: parent
        radius: 16
        color: "#191c20"
        border.color: notice.completed ? "#56c596" : "#ff541c"
        border.width: 2

        Text {
            x: 28; y: 24; width: 594
            color: "#f4f2ee"; font.pixelSize: 24; font.bold: true
            text: notice.completed ? "PRIME UNLIMITED OS AKTUALISIERT" : (notice.busy ? "PRIME UNLIMITED OS WIRD AKTUALISIERT" : "PRIME UNLIMITED OS UPDATE")
        }
        Text {
            x: 28; y: 68; width: 594
            color: "#d5d8de"; font.pixelSize: 17; wrapMode: Text.WordWrap
            text: notice.completed ? ("Version " + notice.installed + " wurde erfolgreich installiert.") : ("Version " + (notice.available || "?") + " ist verfügbar. Installiert ist " + (notice.installed || "?") + ".")
        }
        Text {
            x: 28; y: 108; width: 594; height: 76
            visible: !notice.busy && !notice.completed
            color: "#bfc3c9"; font.pixelSize: 14; wrapMode: Text.WordWrap
            maximumLineCount: 4; elide: Text.ElideRight
            text: notice.notes
        }
        Text {
            x: 28; y: 195; width: 594
            visible: notice.busy || notice.completed
            horizontalAlignment: Text.AlignHCenter
            color: notice.completed ? "#73d6a3" : "#f4f2ee"; font.pixelSize: 18; font.bold: true
            text: notice.completed ? "Installation abgeschlossen" : (notice.phase || "Update wird vorbereitet")
        }
        Rectangle {
            x: 28; y: 236; width: 594; height: 26; radius: 13
            visible: notice.busy || notice.completed
            color: "#3a3f45"
            Rectangle {
                height: parent.height; radius: 13
                color: notice.completed ? "#56c596" : "#ff541c"
                width: parent.width * Math.max(0, Math.min(100, notice.completed ? 100 : notice.progress)) / 100
            }
        }
        Text {
            x: 28; y: 272; width: 594
            visible: notice.busy || notice.completed
            horizontalAlignment: Text.AlignHCenter
            color: "white"; font.pixelSize: 18; font.bold: true
            text: (notice.completed ? 100 : Math.max(0, Math.min(100, notice.progress))) + "%"
        }
        Text {
            x: 28; y: 305; width: 594
            visible: notice.message !== ""
            horizontalAlignment: Text.AlignHCenter
            color: "#ff9b78"; font.pixelSize: 14; wrapMode: Text.WordWrap
            text: notice.message
        }
        Row {
            anchors.horizontalCenter: parent.horizontalCenter
            y: 326; spacing: 16
            Rectangle {
                visible: !notice.busy && !notice.completed
                width: 180; height: 46; radius: 9; color: "#33373c"
                Text { anchors.centerIn: parent; color: "white"; font.bold: true; text: "SPÄTER" }
                MouseArea { anchors.fill: parent; onClicked: notice.post("/api/v1/later") }
            }
            Rectangle {
                visible: !notice.busy && !notice.completed && !notice.restartPending
                width: 210; height: 46; radius: 9; color: "#ff541c"
                Text { anchors.centerIn: parent; color: "white"; font.bold: true; text: "JETZT INSTALLIEREN" }
                MouseArea { anchors.fill: parent; onClicked: notice.post("/api/v1/install") }
            }
            Rectangle {
                visible: notice.completed
                width: 210; height: 46; radius: 9; color: "#56a97f"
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
