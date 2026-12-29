// AUTOMSG edits the message. AUTOINFO shares its data and runs with --login.

var MAX_LINES = 5;
var MAX_WIDTH = 60;

function loadAutoMsg() {
    return v3.data.get("automsg");
}

function saveAutoMsg(msg) {
    v3.data.set("automsg", msg);
}

// Expand colors separately so a trailing pipe cannot consume the next color.
function drawPart(part, fields) {
    var text = part.replace(/\r\n?|\n/g, "\r\n").replace(/\r\n$/, "");
    var chunks = text.split(/\{(date|time|handle|line)\}/);
    for (var i = 0; i < chunks.length; i++) {
        var value = i % 2 ? fields[chunks[i]] : chunks[i];
        if (value) v3.console.print(value);
    }
    v3.console.println("");
}

function displayAutoMsg(msg) {
    v3.console.clear();
    if (!msg) {
        v3.console.println("|C1Auto Message|C3");
        v3.console.println("|C3No auto-message set.");
        return;
    }
    var stamp = String(msg.date || "").split(" ");
    var fields = {
        date: stamp[0].replace(/^(\d\d)\/(\d\d)\/\d\d(\d\d)$/, "$1.$2.$3"),
        time: stamp[1] || "",
        handle: String(msg.handle || "Sysop").replace(/\|/g, "||")
    };
    var wide = v3.console.width >= 80 && v3.ansi.template;
    var top = wide && v3.ansi.template("AUTOMSG.TOP");
    var mid = wide && v3.ansi.template("AUTOMSG.MID");
    var bot = wide && v3.ansi.template("AUTOMSG.BOT");
    drawPart(top || "|C1Auto Message  |C3{date} {time}", fields);
    msg.text.split("\n").forEach(function (line) {
        fields.line = line;
        drawPart(mid && mid.indexOf("{line}") >= 0 ? mid : "|C3{line}", fields);
    });
    drawPart(bot || "|C4-- {handle}|C3", fields);
}

function compose() {
    while (true) {
        v3.console.clear();
        v3.console.println("|C1New Auto Message|C3");
        v3.console.println("|C3Up to 5 lines of 60 characters. Blank line previews. Pipe colors welcome.");
        var lines = [];
        for (var i = 0; i < MAX_LINES; i++) {
            v3.console.print("|C3" + (i + 1) + "> |C4");
            var line = v3.console.getstr(MAX_WIDTH);
            if (!line) break;
            lines.push(line);
        }
        if (!lines.join("").trim()) return false;
        var draft = {
            handle: v3.user.handle,
            text: lines.join("\n"),
            date: v3.util.date("01/02/2006 15:04")
        };
        displayAutoMsg(draft);
        v3.console.print("\r\n|C1Preview   |C4[S]|C3 Save   |C4[R]|C3 Rewrite   |C4[Q/ESC]|C3 Cancel  |C1> |C2");
        var choice = v3.console.getkey().toUpperCase();
        v3.console.println("");
        if (choice === "R") continue;
        if (choice !== "S") return false;
        saveAutoMsg(draft);
        return true;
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
        v3.console.println(compose() ? "|C4Auto-message saved!" : "|C3Auto-message unchanged.");
    }

    if (action === "C" || action === "N") finishScreen();
}
