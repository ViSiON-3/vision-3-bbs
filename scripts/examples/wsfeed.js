// wsfeed.js — Live WebSocket feed, with v3.ws
//
// Shows each text message a server sends as it arrives, and lets the caller
// send lines back. It fits a server that talks in plain lines of text, such
// as a chat bridge or a log feed.
//
// The argument is the server's address. The server must be in allowed_hosts,
// where https:// covers wss:// and http:// covers ws://. Configure in
// doors.json as:
//   { "code": "WSFEED", "name": "Live Feed", "type": "v3_script",
//     "script": "wsfeed.js", "working_directory": "scripts/examples",
//     "args": ["wss://feed.example.com/live"],
//     "allowed_hosts": [ { "url": "https://feed.example.com" } ] }

// clean makes a server's text safe to show: no escape sequences, and control
// characters become spaces. It is shown with writeln, which leaves pipe codes
// alone.
function clean(text) {
    return v3.util.stripAnsi(text).replace(/[\x00-\x1f\x7f-\x9f]+/g, " ");
}

function say(color, text) {
    v3.console.print(color);
    v3.console.writeln(text);
}

function main() {
    v3.console.clear();
    if (!v3.args[0]) {
        say("|12", "This door needs the address of a WebSocket server.");
        return;
    }
    v3.console.println("|09=== |15Live Feed |09===");
    v3.console.println("|07Press |15T|07 to type a line, |15Q|07 to leave.");
    v3.console.println("");

    var ws;
    try {
        ws = v3.ws.connect(v3.args[0], { timeout: 10000 });
    } catch (e) {
        say("|12", e.code === "not_allowed"
            ? "The sysop has not allowed this door to reach that server."
            : "The feed is unavailable right now. Try again later.");
        return;
    }

    // There are no callbacks: take turns between the server and the caller,
    // with waits short enough that neither notices.
    try {
        while (ws.open) {
            var msg = ws.recv(100);
            if (msg !== null) say("|07", clean(msg));

            var key = v3.console.getkey(50).toUpperCase();
            if (key === "Q") {
                ws.close();
                say("|08", "Goodbye.");
                return;
            }
            if (key === "T") {
                // Messages wait while the caller types; none are lost.
                v3.console.print("|11> |15");
                var line = v3.console.getstr(200);
                if (line) ws.send(line);
            }
        }
        say("|08", "The server closed the feed.");
    } catch (e) {
        // recv and send throw when the connection is lost.
        say("|12", "The connection was lost.");
    }
}

main();
v3.console.pause();
