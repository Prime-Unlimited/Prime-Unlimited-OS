package main

// controlCenterTabPayload is embedded in revision 8 so the strict revision 7
// seven-file bundle allowlist remains compatible during the allowlist upgrade.
// main_test.go requires these bytes to match the canonical shared JC11S/JP24
// QRC replacement exactly.
const controlCenterTabPayload = `import QtQuick 2.12
import QtQuick.Layouts 1.12
import "ControlCenter/Entries"
import "ControlCenter/UberEntries"
Item{id:r;Layout.fillWidth:true;Layout.fillHeight:true
Flow{id:f;y:64;width:Math.floor(parent.width/280)*280-24;anchors.horizontalCenter:parent.horizontalCenter;spacing:24
Quantize{} CCContinue{} CCStopTime{} BeatGridEdit{} SplitCue{} CCCrossfaderEnable{} CCCrossfaderCurve{} SmartScratch{} PitchRange{} SamplerVolumeLevel{} BluetoothVolume{} TransitionFxEnable{} MixerMenuEnable{} AbletonLinkEnable{} RecordStatus{} ExternalSoftwareFx{} ComputerMode{} DayModeEnable{}
Loader{width:0;height:0;visible:false;source:"file:///data/prime-unlimited/ui/ControlCenterTiles.qml";onLoaded:{item.flow=f;item.panelLoader=l}}
}
UberEntries{anchors.horizontalCenter:parent.horizontalCenter;anchors.bottom:parent.bottom;anchors.bottomMargin:32}
Loader{id:l;anchors.fill:parent;z:999999;active:false;onLoaded:if(item&&item.closeRequested)item.closeRequested.connect(function(){l.active=false;l.source=""})}
}
`
