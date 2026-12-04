import QtQuick 2.15
import Planck 1.0

Item {
    id: bridge
    visible: false
    property var touchFx: (PlanckGUI && PlanckGUI.views) ? PlanckGUI.views.touchFxView : null
    property string lastCommand: ""
    property int pendingEffectIndex: -1

    function activateRemoteSurface() {
        if (!touchFx) return
        try { touchFx.onVisibleChanged(true) } catch (error) {}
    }

    function request(method, path, body, callback) {
        var xhr = new XMLHttpRequest()
        xhr.open(method, "http://127.0.0.1:9139" + path)
        xhr.setRequestHeader("Content-Type", "application/json")
        xhr.onreadystatechange = function() {
            if (xhr.readyState === XMLHttpRequest.DONE && callback)
                callback(xhr.status, xhr.responseText)
        }
        xhr.send(body || "")
    }

    function safeValue(object, name) {
        try {
            var value = object ? object[name] : undefined
            if (typeof value === "string" || typeof value === "number" || typeof value === "boolean") return value
        } catch (error) {}
        return undefined
    }

    function stateDocument() {
        var result = { available: touchFx !== null, lastCommand: lastCommand }
        if (!touchFx) return result
        for (var key of ["gridColumns", "gridRows", "xPos", "yPos", "loadedEffectName", "assignedChannelIndex", "latched", "touched", "showAllParams", "parameter1", "parameter2"]) {
            var value = safeValue(touchFx, key)
            if (value !== undefined) result[key] = value
        }
        try { result.properties = Object.keys(touchFx).slice(0, 256) } catch (error) { result.inspectError = String(error) }
        try { result.fxList = touchFx.fxList } catch (error) {}
        return result
    }

    function applyCommand(document) {
        if (!document || !document.type) return
        lastCommand = JSON.stringify(document)
        if (!touchFx) return
        try {
            bridge.activateRemoteSurface()
            if (document.type === "effect" && typeof document.value === "string") {
                var effects = ["LFO Echo", "Filter Roll", "Filter Echo", "Filter Dub Echo", "Filter Gate", "Noise Gate", "Filter Reverb", "Flanger", "LFO Filter", "Filter"]
                var effectIndex = effects.indexOf(document.value)
                if (effectIndex >= 0) {
                    pendingEffectIndex = effectIndex
                    effectSelectionTimer.restart()
                }
            } else if (document.type === "channel") {
                var channels = { "1": 0, "2": 1, "3": 2, "4": 3, "M": 4 }
                if (channels[document.value] !== undefined) touchFx.assignedChannelIndex = channels[document.value]
            } else if (document.type === "latch" && typeof document.value === "boolean") {
                touchFx.latched = document.value
            } else if (document.type === "xy") {
                if (document.active === true) {
                    if (typeof document.x === "number") touchFx.xPos = Math.max(0, Math.min(1, document.x))
                    if (typeof document.y === "number") touchFx.yPos = 1 - Math.max(0, Math.min(1, document.y))
                    touchFx.touched = true
                } else {
                    touchFx.touched = false
                    touchFx.xPos = 0.5
                    touchFx.yPos = 0.5
                }
            } else if (document.type === "parameter" && document.index === 1 && typeof document.value === "number") {
                touchFx.parameter1 = Math.max(0, Math.min(1, document.value))
            }
        } catch (error) {
            lastCommand = JSON.stringify({ error: String(error), command: document })
        }
    }

    Timer {
        id: effectSelectionTimer
        interval: 120
        repeat: false
        onTriggered: {
            if (!touchFx || pendingEffectIndex < 0) return
            bridge.activateRemoteSurface()
            touchFx.selectEffect(pendingEffectIndex)
            pendingEffectIndex = -1
        }
    }

    Timer {
        interval: 50
        repeat: true
        running: true
        onTriggered: bridge.request("GET", "/v1/bridge/poll", "", function(status, text) {
            if (status !== 200 || text === "{}") return
            try { bridge.applyCommand(JSON.parse(text)) } catch (error) {}
        })
    }

    Component.onCompleted: bridge.activateRemoteSurface()

    Timer {
        interval: 500
        repeat: true
        running: true
        triggeredOnStart: true
        onTriggered: bridge.request("POST", "/v1/bridge/state", JSON.stringify(bridge.stateDocument()))
    }
}
