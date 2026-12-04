import QtQuick 2.15

Rectangle {
    id: panel
    signal closeRequested()
    color: "#151b24"
    property string pairingCode: "------"
    property string message: "Pairing ist noch nicht aktiv."
    property bool paired: false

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

    Timer { interval: 500; repeat: true; running: true; triggeredOnStart: true; onTriggered: panel.refreshPairingStatus() }

    Text { anchors.horizontalCenter: parent.horizontalCenter; y: 70; text: "REMOTE TOUCH FX"; color: "#eef6fa"; font.pixelSize: 28; font.bold: true }
    Text { anchors.horizontalCenter: parent.horizontalCenter; y: 145; text: panel.pairingCode; color: "#20e3a1"; font.pixelSize: 72; font.letterSpacing: 8 }
    Text { anchors.horizontalCenter: parent.horizontalCenter; y: 245; text: panel.message; color: "#aebbc5"; font.pixelSize: 17 }
    Rectangle {
        anchors.horizontalCenter: parent.horizontalCenter; y: 310; width: 280; height: 66; radius: 8; color: pair.pressed ? "#15ad7c" : "#20e3a1"
        Text { anchors.centerIn: parent; text: panel.paired ? "NEU KOPPELN" : "PAIRING STARTEN"; color: "#07130f"; font.pixelSize: 20; font.bold: true }
        MouseArea { id: pair; anchors.fill: parent; onClicked: panel.startPairing() }
    }
    Text { anchors.right: parent.right; anchors.top: parent.top; anchors.margins: 24; text: "×"; color: "white"; font.pixelSize: 42
        MouseArea { anchors.fill: parent; anchors.margins: -20; onClicked: panel.closeRequested() }
    }
}
