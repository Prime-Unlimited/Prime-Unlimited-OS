import QtQuick 2.12
import QtQuick.Layouts 1.12
import "Entries"
import "Entries/Base"
import "Base"

FlickableTabContent {
    visible: true
    width: PrefsComponentSizes.Widths.Default
    content: [
        ProductName {},
        Update {},
        Loader {
            Layout.fillWidth: true
            Layout.preferredHeight: 52
            width: PrefsComponentSizes.Widths.Default
            height: 52
            source: "file:///data/prime-unlimited/os/ui/AboutExtras.qml"
        },
        UpdateFirmware {},
        MidiDevices {},
        OtherUpdates {},
        Item {
            width: 1
            height: 16
        },
        Analytics {},
        Legal {},
        GatherDebugInformation {},
        FactoryReset {}
    ]
}
