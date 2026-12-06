import QtQuick 2.12

Item {
    id: trigger
    anchors.fill: parent
    property string detail: "OS update"
    property bool busy: false
    property bool dialogOpen: false
    property string sessionKey: ""
    property string installed: ""
    property string available: ""
    property string notes: ""
    property string message: ""
    property string phase: ""
    property int progress: 0
    property bool updateAvailable: false
    property bool offline: false
    property bool restartPending: false
    property bool installing: false
    property bool completed: false

    Rectangle {
        width: 220
        height: 40
        radius: 8
        color: "#e6191d22"
        border.color: trigger.busy ? "#73d6a3" : "#ff541c"
        border.width: 1
        x: 16
        y: 16
        visible: !trigger.dialogOpen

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

    Item {
        anchors.fill: parent
        visible: trigger.dialogOpen

        Rectangle { anchors.fill: parent; color: "#99000000" }
        MouseArea { anchors.fill: parent }

        Rectangle {
            width: Math.min(parent.width - 48, 560)
            height: 390
            anchors.centerIn: parent
            radius: 10
            color: "#20262d"
            border.color: "#58616a"
            border.width: 1

            Text {
                x: 24; y: 22; width: parent.width - 48
                horizontalAlignment: Text.AlignHCenter
                color: "#f4f6f8"; font.pixelSize: 22; font.weight: Font.DemiBold
                text: trigger.titleText()
            }
            Text {
                x: 24; y: 64; width: parent.width - 48
                horizontalAlignment: Text.AlignHCenter
                color: "#d9dee3"; font.pixelSize: 16; wrapMode: Text.WordWrap
                text: trigger.versionLine()
            }
            Text {
                x: 24; y: 112; width: parent.width - 48; height: 72
                visible: !trigger.installing && !trigger.completed
                horizontalAlignment: Text.AlignHCenter
                color: "#b9c1c8"; font.pixelSize: 14; wrapMode: Text.WordWrap
                maximumLineCount: 4; elide: Text.ElideRight
                text: trigger.notes
            }
            Text {
                x: 24; y: 188; width: parent.width - 48
                visible: trigger.installing || trigger.completed
                horizontalAlignment: Text.AlignHCenter
                color: trigger.completed ? "#73d6a3" : "#f4f2ee"; font.pixelSize: 16; font.bold: true
                text: trigger.phaseLabel()
            }
            Rectangle {
                x: 24; y: 224; width: parent.width - 48; height: 22; radius: 11
                visible: trigger.installing || trigger.completed
                color: "#3a3f45"
                Rectangle {
                    height: parent.height; radius: 11
                    color: trigger.completed ? "#56c596" : "#ff541c"
                    width: parent.width * Math.max(0, Math.min(100, trigger.completed ? 100 : trigger.progress)) / 100
                }
            }
            Text {
                x: 24; y: 252; width: parent.width - 48
                visible: trigger.installing || trigger.completed
                horizontalAlignment: Text.AlignHCenter
                color: "white"; font.pixelSize: 16; font.bold: true
                text: (trigger.completed ? 100 : Math.max(0, Math.min(100, trigger.progress))) + "%"
            }
            Text {
                x: 24; y: 286; width: parent.width - 48
                visible: trigger.message !== ""
                horizontalAlignment: Text.AlignHCenter
                color: "#ff9b78"; font.pixelSize: 14; wrapMode: Text.WordWrap
                text: trigger.message
            }
            Row {
                anchors.horizontalCenter: parent.horizontalCenter
                y: 332; spacing: 12
                Rectangle {
                    visible: trigger.updateAvailable && !trigger.installing && !trigger.completed && !trigger.restartPending
                    width: 120; height: 42; radius: 8; color: "#33373c"
                    Text { anchors.centerIn: parent; color: "white"; font.bold: true; text: "Later" }
                    MouseArea { anchors.fill: parent; onClicked: trigger.post("/api/v1/later", true) }
                }
                Rectangle {
                    visible: trigger.updateAvailable && !trigger.installing && !trigger.completed && !trigger.restartPending
                    width: 180; height: 42; radius: 8; color: "#ff541c"
                    Text { anchors.centerIn: parent; color: "white"; font.bold: true; text: "Install now" }
                    MouseArea { anchors.fill: parent; onClicked: trigger.install() }
                }
                Rectangle {
                    visible: !trigger.installing
                    width: 120; height: 42; radius: 8; color: "#33373c"
                    Text { anchors.centerIn: parent; color: "white"; font.bold: true; text: "Close" }
                    MouseArea { anchors.fill: parent; onClicked: trigger.closeDialog() }
                }
            }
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
                if (!/^[0-9a-fA-F]{64}$/.test(token)) trigger.fail("Not ready")
                else trigger.postCheck(token)
                return
            }
            if (tokenLoader.status === Loader.Error) trigger.fail("Not ready")
        }
    }

    Timer {
        id: giveUp
        interval: 12000
        onTriggered: trigger.fail("Timed out")
    }

    Timer {
        interval: 500
        repeat: true
        running: trigger.dialogOpen && trigger.installing
        onTriggered: trigger.refreshStatus()
    }

    function titleText() {
        if (trigger.completed) return "PRIME UNLIMITED OS UPDATED"
        if (trigger.installing) return "PRIME UNLIMITED OS UPDATING"
        return "PRIME UNLIMITED OS UPDATE"
    }

    function versionLine() {
        if (trigger.completed) return "Version " + trigger.installed + " is now installed."
        if (trigger.offline) return "Installed version is " + (trigger.installed || "?") + ". The update channel is offline."
        if (trigger.updateAvailable) return "Version " + (trigger.available || "?") + " is available. Installed version is " + (trigger.installed || "?") + "."
        if (trigger.installed !== "" && trigger.installed === trigger.available) return "Version " + trigger.installed + " is already installed."
        return "Installed version is " + (trigger.installed || "?") + "."
    }

    function phaseLabel() {
        if (trigger.completed) return "Installation complete"
        var known = {
            "Update wird vorbereitet": "Preparing the update",
            "Paket wird heruntergeladen": "Downloading the package",
            "Signatur und Paket werden geprüft": "Checking the signature and package",
            "Inaktiver System-Slot wird vorbereitet": "Preparing the inactive slot",
            "Rollback-Daten werden geschrieben": "Writing rollback data",
            "Neuer System-Slot wird aktiviert": "Activating the new slot",
            "Systemdienste werden geprüft": "Checking system services"
        }
        if (known[trigger.phase]) return known[trigger.phase]
        return trigger.phase || "Preparing the update"
    }

    function openUpdate() {
        if (trigger.busy || trigger.dialogOpen) return
        trigger.busy = true
        trigger.detail = "Checking"
        giveUp.restart()
        tokenLoader.active = true
        tokenLoader.source = "file:///data/prime-unlimited/os/ui/UpdateNotice.qml"
    }

    function fail(label) {
        giveUp.stop()
        tokenLoader.source = ""
        trigger.busy = false
        trigger.detail = label
    }

    function applyStatus(payload) {
        trigger.installed = payload.installed || ""
        trigger.available = payload.available || trigger.available
        trigger.updateAvailable = payload.updateAvailable === true
        trigger.offline = payload.offline === true
        trigger.restartPending = payload.restartPending === true
        trigger.installing = payload.busy === true
        trigger.phase = payload.phase || ""
        trigger.progress = Number(payload.progress || 0)
        trigger.message = payload.error || ""
        if (trigger.offline && trigger.message === "") trigger.message = "No network connection"
        trigger.completed = !trigger.updateAvailable && !trigger.offline && trigger.message === "" && trigger.installed !== "" && trigger.installed === trigger.available
    }

    function showDialog(payload) {
        giveUp.stop()
        tokenLoader.source = ""
        trigger.busy = false
        trigger.detail = "OS update"
        if (payload) trigger.applyStatus(payload)
        trigger.dialogOpen = true
        trigger.loadNotes()
    }

    function closeDialog() {
        if (trigger.installing) return
        var done = trigger.completed
        trigger.dialogOpen = false
        trigger.completed = false
        trigger.detail = "OS update"
        if (done) trigger.post("/api/v1/dismiss", false)
        trigger.sessionKey = ""
    }

    function postCheck(token) {
        trigger.sessionKey = token
        var request = new XMLHttpRequest()
        request.timeout = 10000
        request.onreadystatechange = function() {
            if (request.readyState !== XMLHttpRequest.DONE) return
            var payload = null
            try { payload = JSON.parse(request.responseText) } catch (e) { payload = null }
            if (request.status === 401 || request.status === 403) {
                trigger.sessionKey = ""
                trigger.fail("Not ready")
                return
            }
            if (payload && payload.error && request.status >= 400) {
                trigger.message = payload.error
                trigger.updateAvailable = false
                trigger.showDialog(null)
                return
            }
            if (request.status >= 200 && request.status < 300 && payload) trigger.showDialog(payload)
            else trigger.fail("Check failed")
        }
        request.onerror = function() { trigger.fail("Unreachable") }
        request.ontimeout = function() { trigger.fail("Timed out") }
        request.open("POST", "http://127.0.0.1:8100/api/v1/check")
        request.setRequestHeader("Authorization", "Bearer " + trigger.sessionKey)
        request.send("{}")
    }

    function loadNotes() {
        var request = new XMLHttpRequest()
        request.timeout = 4000
        request.onreadystatechange = function() {
            if (request.readyState !== XMLHttpRequest.DONE || request.status !== 200) return
            try { trigger.notes = String(JSON.parse(request.responseText).notes || "").substring(0, 800) } catch (e) {}
        }
        request.open("GET", "http://127.0.0.1:8100/api/v1/notes")
        request.send()
    }

    function refreshStatus() {
        var request = new XMLHttpRequest()
        request.timeout = 2000
        request.onreadystatechange = function() {
            if (request.readyState !== XMLHttpRequest.DONE || request.status !== 200) return
            try { trigger.applyStatus(JSON.parse(request.responseText)) } catch (e) {}
        }
        request.open("GET", "http://127.0.0.1:8100/api/v1/status")
        request.send()
    }

    function install() {
        if (trigger.installing || !trigger.updateAvailable) return
        trigger.installing = true
        trigger.completed = false
        trigger.phase = "Preparing the update"
        trigger.progress = 5
        trigger.message = ""
        trigger.post("/api/v1/install", false)
    }

    function post(path, closeAfter) {
        if (trigger.sessionKey.length !== 64) {
            trigger.message = "Updater not ready"
            trigger.installing = false
            return
        }
        var request = new XMLHttpRequest()
        request.timeout = 150000
        request.onreadystatechange = function() {
            if (request.readyState !== XMLHttpRequest.DONE) return
            var payload = null
            try { payload = JSON.parse(request.responseText) } catch (e) { payload = null }
            if (request.status >= 200 && request.status < 300 && payload && !payload.error) {
                trigger.applyStatus(payload)
                if (closeAfter) trigger.closeDialog()
            } else {
                trigger.installing = false
                trigger.message = (payload && payload.error) || "Update failed"
            }
        }
        request.onerror = function() { trigger.installing = false; trigger.message = "Updater unreachable" }
        request.ontimeout = function() { trigger.installing = false; trigger.message = "Update timed out"; trigger.refreshStatus() }
        request.open("POST", "http://127.0.0.1:8100" + path)
        request.setRequestHeader("Authorization", "Bearer " + trigger.sessionKey)
        request.send("{}")
    }
}
