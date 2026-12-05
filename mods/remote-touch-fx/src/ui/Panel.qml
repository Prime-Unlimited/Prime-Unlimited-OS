import QtQuick 2.15

Rectangle {
    id: panel
    signal closeRequested()
    color: "#151b24"
    property string pairingCode: "------"
    property string message: "Pairing ist noch nicht aktiv."
    property bool paired: false
    property string httpUrl: ""
    property string qrData: ""
    property string qrKind: ""
    readonly property string apkUrl: "https://github.com/Prime-Unlimited/Prime-Unlimited-OS/releases/download/remote-touch-fx-android-v0.2.0/remote-touch-fx-android-v0.2.0.apk"

    function encode(value) { return encodeURIComponent(value) }
    function showQr(kind, value) { qrKind = kind; qrData = value }

    function loadInfo() {
        var xhr = new XMLHttpRequest()
        xhr.open("GET", "http://127.0.0.1:9139/v1/info")
        xhr.onreadystatechange = function() {
            if (xhr.readyState === XMLHttpRequest.DONE && xhr.status === 200)
                panel.httpUrl = JSON.parse(xhr.responseText).httpUrl || ""
        }
        xhr.send("")
    }

    function startPairing() {
        panel.paired = false
        var xhr = new XMLHttpRequest()
        xhr.open("POST", "http://127.0.0.1:9139/v1/pair/start")
        xhr.onreadystatechange = function() {
            if (xhr.readyState !== XMLHttpRequest.DONE) return
            if (xhr.status === 200) {
                var response = JSON.parse(xhr.responseText)
                panel.pairingCode = response.code
                panel.message = "Code in der Android-App eingeben. 5 Minuten gültig."
            } else panel.message = "Remote-Touch-FX-Dienst ist nicht erreichbar."
        }
        xhr.send("")
    }

    function refreshPairingStatus() {
        var xhr = new XMLHttpRequest()
        xhr.open("GET", "http://127.0.0.1:9139/v1/pair/status")
        xhr.onreadystatechange = function() {
            if (xhr.readyState !== XMLHttpRequest.DONE || xhr.status !== 200) return
            var response = JSON.parse(xhr.responseText)
            if (response.paired) {
                panel.paired = true
                panel.pairingCode = "✓"
                panel.message = "Android-App erfolgreich gekoppelt."
            }
        }
        xhr.send("")
    }

    Component.onCompleted: panel.loadInfo()
    Timer { interval: 500; repeat: true; running: true; triggeredOnStart: true; onTriggered: panel.refreshPairingStatus() }

    Text { anchors.horizontalCenter: parent.horizontalCenter; y: 70; text: "REMOTE TOUCH FX"; color: "#eef6fa"; font.pixelSize: 28; font.bold: true }
    Text { anchors.horizontalCenter: parent.horizontalCenter; y: 145; text: panel.pairingCode; color: "#20e3a1"; font.pixelSize: 72; font.letterSpacing: 8 }
    Text { anchors.horizontalCenter: parent.horizontalCenter; y: 245; text: panel.message; color: "#aebbc5"; font.pixelSize: 17 }
    Rectangle {
        x: parent.width / 2 - 350; y: 310; width: 220; height: 66; radius: 8; color: pair.pressed ? "#15ad7c" : "#20e3a1"
        Text { anchors.centerIn: parent; text: panel.paired ? "NEU KOPPELN" : "PAIRING STARTEN"; color: "#07130f"; font.pixelSize: 20; font.bold: true }
        MouseArea { id: pair; anchors.fill: parent; onClicked: panel.startPairing() }
    }
    Rectangle { x: parent.width / 2 - 110; y: 310; width: 220; height: 66; radius: 8; color: panel.qrKind === "apk" ? "#3b4b5e" : "#293342"
        Text { anchors.centerIn: parent; text: "APK QR"; color: "white"; font.pixelSize: 20; font.bold: true }
        MouseArea { anchors.fill: parent; onClicked: panel.showQr("apk", panel.apkUrl) }
    }
    Rectangle { x: parent.width / 2 + 130; y: 310; width: 220; height: 66; radius: 8; color: panel.qrKind === "http" ? "#3b4b5e" : "#293342"; opacity: panel.httpUrl === "" ? .4 : 1
        Text { anchors.centerIn: parent; text: "HTTP QR"; color: "white"; font.pixelSize: 20; font.bold: true }
        MouseArea { anchors.fill: parent; enabled: panel.httpUrl !== ""; onClicked: panel.showQr("http", panel.httpUrl) }
    }
    Image {
        x: panel.qrKind === "http" ? parent.width / 2 + 150 : parent.width / 2 - 90
        y: 395; width: 180; height: 180; visible: panel.qrData !== ""
        fillMode: Image.PreserveAspectFit
        source: visible ? "https://api.qrserver.com/v1/create-qr-code/?size=240x240&data=" + panel.encode(panel.qrData) : ""
    }
    Text { anchors.right: parent.right; anchors.top: parent.top; anchors.margins: 24; text: "×"; color: "white"; font.pixelSize: 42
        MouseArea { anchors.fill: parent; anchors.margins: -20; onClicked: panel.closeRequested() }
    }
}
