// AUTOMSG edits the message. AUTOINFO shares its data and runs with --login.

var MAX_LINES = 5;
var MAX_WIDTH = 60;

function loadAutoMsg() {
    return v3.data.get("automsg");
}

function saveAutoMsg(msg) {
    v3.data.set("automsg", msg);
}

function displayAutoMsg(msg) {
    v3.console.clear();
    v3.console.println("|C1Auto Message|C3");
    v3.console.println("");
    if (!msg) {
        v3.console.println("|C3No auto-message set.");
        return;
    }
    v3.console.println("|C3From |C4" + msg.handle + "  |C3Posted |C4" + msg.date);
    v3.console.println("");
    var lines = msg.text.split("\n");
    for (var i = 0; i < lines.length; i++) {
        v3.console.println("|C3" + lines[i]);
    }
}

function finishScreen() {
    if (v3.console.pauseAfter) v3.console.pauseAfter();
    else v3.console.pause();
}

var msg = loadAutoMsg();
var hasMessage = !!(msg && typeof msg.text === "string" && msg.text.trim());
if (v3.args[0] === "--login") {
    if (hasMessage) {
        displayAutoMsg(msg);
        finishScreen();
    }
} else {
    displayAutoMsg(hasMessage ? msg : null);
    v3.console.println("");
    var action = "";
    if (Number(v3.user.accessLevel) === 255) {
        if (hasMessage) {
            v3.console.print("|C4[N]|C3 New  |C4[C]|C3 Clear  |C4[Q/ESC]|C3 Back |C1> |C4");
            action = v3.console.getkey().toUpperCase();
            v3.console.println("");
            if (action === "C") {
                v3.console.print("|C3Clear the auto-message and stop showing it at login (y/N)? ");
                var confirmClear = v3.console.getkey().toUpperCase();
                v3.console.println("");
                if (confirmClear === "Y") {
                    v3.data.delete("automsg");
                    v3.console.println("|C4Auto-message cleared.");
                } else {
                    v3.console.println("|C3Auto-message unchanged.");
                }
            }
        } else if (v3.console.yesno("|C3Leave a new auto-message")) {
            action = "N";
        }
    }
    if (action === "N") {
        v3.console.println("|C3Enter your message (up to " + MAX_LINES + " lines, blank line to finish):");
        var lines = [];
        for (var i = 0; i < MAX_LINES; i++) {
            v3.console.print("|C3" + (i + 1) + "> |C4");
            var line = v3.console.getstr(MAX_WIDTH);
            if (!line || line.length === 0) break;
            lines.push(line);
        }

        if (lines.join("\n").trim()) {
            saveAutoMsg({
                handle: v3.user.handle,
                text: lines.join("\n"),
                date: v3.util.date("01/02/2006 15:04")
            });
            v3.console.println("");
            v3.console.println("|C4Auto-message saved!");
        }
    }

    if (action === "C" || action === "N") finishScreen();
}
