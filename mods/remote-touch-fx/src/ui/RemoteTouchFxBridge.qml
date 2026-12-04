import QtQuick 2.15
import Planck 1.0

Item {
    id: bridge
    visible: false
    property var touchFx: (PlanckGUI && PlanckGUI.views) ? PlanckGUI.views.touchFxView : null
    property string lastCommand: ""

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
        for (var key of ["effectName", "selectedEffectName", "currentEffectName", "latched", "touched", "showAllParams"]) {
            var value = safeValue(touchFx, key)
            if (value !== undefined) result[key] = value
        }
        try { result.properties = Object.keys(touchFx).slice(0, 256) } catch (error) { result.inspectError = String(error) }
        return result
    }

    function applyCommand(document) {
        // The first hardware run records the real TouchFxViewInterface surface.
        // Mutation remains fail-closed until a property is verified on Engine OS.
        if (!document || !document.type) return
        lastCommand = JSON.stringify(document)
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

    Timer {
        interval: 500
        repeat: true
        running: true
        triggeredOnStart: true
        onTriggered: bridge.request("POST", "/v1/bridge/state", JSON.stringify(bridge.stateDocument()))
    }
}
