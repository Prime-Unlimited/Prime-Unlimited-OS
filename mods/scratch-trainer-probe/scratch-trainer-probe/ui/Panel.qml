import QtQuick 2.12
Rectangle {
 id: panel
 color: "#101419"
 signal closeRequested()
 property int difficulty: 0
 property int selected: 0
 property int bpm: 80
 property int rounds: 4
 property var exercises: ["Baby Scratch","Forward Scratch","Backward Scratch","Chirp","Transform","One-click Flare","Two-click Flare","Crab"]
 property var levels: ["Beginner","Intermediate","Advanced"]
 property string notice: "Training input and layout switching pending hardware integration"
 MouseArea { anchors.fill: parent }
 Rectangle {
   x:0;y:0;width:parent.width;height:82;color:"#1b2027"
   Image { x:24;y:10;width:154;height:63;source:"tile.png" }
   Text { x:200;anchors.verticalCenter:parent.verticalCenter;text:"SCRATCH TRAINER";color:"#f2f0ea";font.pixelSize:30;font.bold:true }
   Rectangle { anchors.right:parent.right;anchors.rightMargin:24;anchors.verticalCenter:parent.verticalCenter;width:64;height:52;radius:6;color:"#303640"
     Text { anchors.centerIn:parent;text:"×";color:"white";font.pixelSize:36 }
     MouseArea { anchors.fill:parent;onClicked:panel.closeRequested() }
   }
 }
 Text { x:28;y:102;text:"EXERCISES";color:"#ff5a1f";font.pixelSize:20;font.bold:true }
 Text { x:panel.width*0.55-150;y:102;text:"BEST SCORE";color:"#aeb6bf";font.pixelSize:16 }
 ListView {
   id: list
   x:28;y:140;width:panel.width*0.55-44;height:panel.height-220
   clip:true;spacing:5;model:panel.exercises
   delegate: Rectangle {
     width:list.width;height:66;radius:5;color:index===panel.selected?"#34343a":"#20252c"
     border.color:index===panel.selected?"#ff5a1f":"#303640"
     Text { x:18;anchors.verticalCenter:parent.verticalCenter;text:modelData;color:"#f2f0ea";font.pixelSize:22 }
     Text { anchors.right:parent.right;anchors.rightMargin:20;anchors.verticalCenter:parent.verticalCenter;text:"—";color:"#aeb6bf";font.pixelSize:24 }
     MouseArea { anchors.fill:parent;onClicked:panel.selected=index }
   }
 }
 Column {
   x:panel.width*0.57;y:102;width:panel.width*0.40;spacing:16
   Text { text:"TRAINING SETTINGS";color:"#ff5a1f";font.pixelSize:20;font.bold:true }
   Text { text:panel.exercises[panel.selected];color:"#f2f0ea";font.pixelSize:28;font.bold:true }
   Text { text:"DIFFICULTY";color:"#aeb6bf";font.pixelSize:16 }
   Row {
     spacing:6
     Repeater { model:panel.levels
       Rectangle { width:(panel.width*0.40-12)/3;height:54;radius:5;color:index===panel.difficulty?"#ff5a1f":"#303640"
         Text { anchors.centerIn:parent;text:modelData;color:index===panel.difficulty?"#101419":"white";font.pixelSize:16 }
         MouseArea { anchors.fill:parent;onClicked:panel.difficulty=index }
       }
     }
   }
   Text { text:"TEMPO";color:"#aeb6bf";font.pixelSize:16 }
   Row { spacing:12
     Repeater { model:["−",panel.bpm+" BPM","+"]
       Rectangle { width:index===1?150:60;height:54;radius:5;color:"#303640"
         Text { anchors.centerIn:parent;text:modelData;color:"white";font.pixelSize:22 }
         MouseArea { anchors.fill:parent;enabled:index!==1;onClicked:panel.bpm=Math.max(40,Math.min(180,panel.bpm+(index===0?-5:5))) }
       }
     }
   }
   Text { text:"ROUNDS";color:"#aeb6bf";font.pixelSize:16 }
   Row { spacing:12
     Repeater { model:["−",String(panel.rounds),"+"]
       Rectangle { width:index===1?150:60;height:54;radius:5;color:"#303640"
         Text { anchors.centerIn:parent;text:modelData;color:"white";font.pixelSize:22 }
         MouseArea { anchors.fill:parent;enabled:index!==1;onClicked:panel.rounds=Math.max(1,Math.min(16,panel.rounds+(index===0?-1:1))) }
       }
     }
   }
   Text { width:parent.width;wrapMode:Text.WordWrap;text:panel.notice;color:"#aeb6bf";font.pixelSize:16 }
 }
 Text { x:28;anchors.bottom:parent.bottom;anchors.bottomMargin:22;text:"PRIME UNLIMITED  /  TRAINING PREVIEW";color:"#858e98";font.pixelSize:15 }
}
