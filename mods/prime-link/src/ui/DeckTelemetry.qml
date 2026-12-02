import QtQuick 2.12
import Planck 1.0

Item {
    id: root
    anchors.fill: parent
    property var snapshots: []
    property string status: "Deck data unavailable"
    property string bridgeToken: ""
    property bool bridgeBusy: false
    property var remoteSnapshots: []
    property string remoteStatus: "Remote peer disconnected"
    property bool remoteBusy: false
    property string remoteAudioStatus: "Remote audio unavailable"
    property bool remoteAudioBusy: false
    property int remoteMixerSlot: 4

    onBridgeTokenChanged: {
        remoteSnapshots = []
        remoteStatus = "Remote peer disconnected"
        remoteAudioStatus = "Remote audio unavailable"
    }

    function value(path, field, fallback) {
        try {
            var p = Planck.getProperty(path)
            if (!p || !p.translator) return fallback
            var t = p.translator
            if (typeof t[field] !== "undefined" && t[field] !== null) return t[field]
        } catch (e) {}
        return fallback
    }

    function numberValue(path) {
        var raw = value(path, "unnormalized", null)
        if (raw === null) raw = value(path, "value", null)
        if (raw === null || raw === "") return null
        var n = Number(raw)
        return isFinite(n) ? n : null
    }

    function displayNumber(n) {
        return n === null ? "?" : Number(n).toFixed(1)
    }

    function sendSnapshot(decks) {
        if (bridgeBusy || !/^[0-9a-f]{64}$/.test(bridgeToken)) return
        var bounded = []
        for (var i = 0; i < decks.length && i < 4; ++i) {
            var d = decks[i]
            bounded.push({
                deck: d.deck,
                title: String(d.title || "").slice(0, 96),
                artist: String(d.artist || "").slice(0, 96),
                bpm: d.bpm,
                position: d.position,
                length: d.length,
                playState: d.playState === null ? null : String(d.playState)
            })
        }
        var request = new XMLHttpRequest()
        bridgeBusy = true
        request.timeout = 1000
        request.onreadystatechange = function() {
            if (request.readyState === XMLHttpRequest.DONE) bridgeBusy = false
        }
        request.onerror = function() { bridgeBusy = false }
        request.ontimeout = function() { bridgeBusy = false }
        request.open("POST", "http://127.0.0.1:8788/v1/decks")
        request.setRequestHeader("Content-Type", "application/json")
        request.setRequestHeader("Authorization", "Bearer " + bridgeToken)
        request.send(JSON.stringify({decks: bounded}))
    }

    function readRemote() {
        if (remoteBusy || !/^[0-9a-f]{64}$/.test(bridgeToken)) return
        var token = bridgeToken
        var request = new XMLHttpRequest()
        remoteBusy = true
        request.timeout = 1000
        request.onreadystatechange = function() {
            if (request.readyState !== XMLHttpRequest.DONE) return
            remoteBusy = false
            if (token !== bridgeToken) return
            if (request.status !== 200) {
                remoteSnapshots = []
                remoteStatus = "Remote peer disconnected"
                return
            }
            try {
                var reply = JSON.parse(request.responseText)
                var age = Date.now() - Date.parse(reply.updated)
                if (!reply.status || reply.status.version !== 1 ||
                        reply.status.type !== "deck_status" ||
                        !Array.isArray(reply.status.decks) ||
                        reply.status.decks.length > 4 ||
                        !reply.updated || !isFinite(age) || age < 0 || age > 3000) {
                    remoteSnapshots = []
                    remoteStatus = "Remote deck data stale"
                    return
                }
                remoteSnapshots = reply.status.decks
                remoteStatus = "Remote deck status"
            } catch (e) {
                remoteSnapshots = []
                remoteStatus = "Remote deck data unavailable"
            }
        }
        request.onerror = function() { remoteBusy = false }
        request.ontimeout = function() { remoteBusy = false }
        request.open("GET", "http://127.0.0.1:8788/v1/remote")
        request.setRequestHeader("Authorization", "Bearer " + token)
        request.send()
    }

    function readRemoteAudio() {
        if (remoteAudioBusy || !/^[0-9a-f]{64}$/.test(bridgeToken)) return
        var token = bridgeToken
        var request = new XMLHttpRequest()
        remoteAudioBusy = true
        request.timeout = 1000
        request.onreadystatechange = function() {
            if (request.readyState !== XMLHttpRequest.DONE) return
            remoteAudioBusy = false
            if (token !== bridgeToken) return
            if (request.status !== 200) {
                remoteAudioStatus = "Remote audio unavailable"
                return
            }
            try {
                var reply = JSON.parse(request.responseText)
                var age = Date.now() - Date.parse(reply.updated)
                remoteAudioStatus = reply.ready && isFinite(age) && age >= 0 && age < 3000
                    ? "Remote audio received · Deck " + remoteMixerSlot + " routing pending"
                    : "Remote audio unavailable"
            } catch (e) {
                remoteAudioStatus = "Remote audio unavailable"
            }
        }
        request.onerror = function() { remoteAudioBusy = false }
        request.ontimeout = function() { remoteAudioBusy = false }
        request.open("GET", "http://127.0.0.1:8788/v1/audio/remote/status")
        request.setRequestHeader("Authorization", "Bearer " + token)
        request.send()
    }

    function refresh() {
        var active = []
        try {
            var p = Planck.getProperty("/GUI/Decks/ActiveDecks")
            if (p && p.translator && p.translator.entries) active = p.translator.entries
        } catch (e) {}
        var next = []
        for (var i = 0; i < active.length && i < 4; ++i) {
            var n = Number(active[i])
            if (!isFinite(n) || n < 1 || n > 4) continue
            var base = "/Engine/Deck" + n
            next.push({
                deck: n,
                title: value(base + "/Track/TrackName", "string", ""),
                artist: value(base + "/Track/ArtistName", "string", ""),
                bpm: numberValue(base + "/Track/CurrentBPM"),
                position: numberValue(base + "/Track/SongPosition"),
                length: numberValue(base + "/Track/TrackLength"),
                playState: value(base + "/PlayState", "state", null)
            })
        }
        snapshots = next
        status = next.length ? "Local deck status" : "No active deck data"
        sendSnapshot(next)
    }

    Timer {
        interval: 500
        repeat: true
        running: root.visible && (typeof planckQuickView === "undefined" || planckQuickView.isMainScreen)
        triggeredOnStart: true
        onTriggered: root.refresh()
    }

    Timer {
        interval: 1000
        repeat: true
        running: root.visible && (typeof planckQuickView === "undefined" || planckQuickView.isMainScreen)
        triggeredOnStart: true
        onTriggered: {
            root.readRemote()
            root.readRemoteAudio()
        }
    }

    Rectangle {
        width: 300
        height: Math.min(360, 38 + column.implicitHeight)
        x: Math.max(0, root.width - width - 8)
        y: 8
        radius: 6
        color: "#e6191d22"
        border.color: "#59616a"
        Column {
            id: column
            anchors.fill: parent
            anchors.margins: 8
            spacing: 4
            Text { text: root.status; color: "#f2f4f5"; font.bold: true }
            Repeater {
                model: root.snapshots
                delegate: Column {
                    width: column.width
                    Text {
                        width: parent.width
                        color: "#cbd6e3"
                        elide: Text.ElideRight
                        text: "Deck " + modelData.deck + ": " + (modelData.artist || "?") + " — " + (modelData.title || "?")
                    }
                    Text {
                        color: "#9db0c5"
                        text: "BPM " + root.displayNumber(modelData.bpm)
                            + "   Position " + root.displayNumber(modelData.position)
                            + "   State " + (modelData.playState === null ? "?" : String(modelData.playState))
                    }
                }
            }
            Text { text: "Remote DJ → Deck " + root.remoteMixerSlot + " (planned)"; color: "#f2f4f5"; font.bold: true }
            Text { text: root.remoteStatus; color: "#9db0c5" }
            Repeater {
                model: root.remoteSnapshots
                delegate: Column {
                    width: column.width
                    Text {
                        width: parent.width
                        color: "#cbd6e3"
                        elide: Text.ElideRight
                        text: "Remote Deck " + modelData.deck + ": " + (modelData.artist || "?") + " — " + (modelData.title || "?")
                    }
                    Text {
                        color: "#9db0c5"
                        text: "BPM " + root.displayNumber(modelData.bpm)
                            + "   Position " + root.displayNumber(modelData.position)
                            + "   State " + (modelData.playState === null ? "?" : String(modelData.playState))
                    }
                }
            }
            Text { text: root.remoteAudioStatus; color: "#9db0c5"; width: parent.width; wrapMode: Text.Wrap }
        }
    }
}
