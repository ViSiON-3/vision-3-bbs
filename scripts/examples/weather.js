// weather.js — Local weather from a web API, with v3.http
//
// Shows the current weather at one place, from Open-Meteo (open-meteo.com),
// which needs no key. Its free service is for non-commercial use.
//
// The arguments are latitude, longitude and the name to show; add "F" for
// Fahrenheit and miles. The server must be in allowed_hosts. Configure in
// doors.json as:
//   { "code": "WEATHER", "name": "Local Weather", "type": "v3_script",
//     "script": "weather.js", "working_directory": "scripts/examples",
//     "args": ["38.72", "-9.14", "Lisbon"],
//     "allowed_hosts": [ { "url": "https://api.open-meteo.com" } ] }

var SERVER = "https://api.open-meteo.com";

// What the API's weather_code numbers mean (WMO code table 4677).
var SKY = {
    0: "Clear", 1: "Mostly clear", 2: "Partly cloudy", 3: "Overcast",
    45: "Fog", 48: "Freezing fog",
    51: "Light drizzle", 53: "Drizzle", 55: "Heavy drizzle",
    56: "Freezing drizzle", 57: "Freezing drizzle",
    61: "Light rain", 63: "Rain", 65: "Heavy rain",
    66: "Freezing rain", 67: "Freezing rain",
    71: "Light snow", 73: "Snow", 75: "Heavy snow", 77: "Snow grains",
    80: "Light showers", 81: "Showers", 82: "Violent showers",
    85: "Snow showers", 86: "Heavy snow showers",
    95: "Thunderstorm", 96: "Thunderstorm with hail", 99: "Thunderstorm with hail"
};

function fetchWeather(lat, lon, fahrenheit) {
    var url = SERVER + "/v1/forecast" +
        "?latitude=" + encodeURIComponent(lat) +
        "&longitude=" + encodeURIComponent(lon) +
        "&current=temperature_2m,relative_humidity_2m,weather_code,wind_speed_10m";
    if (fahrenheit) url += "&temperature_unit=fahrenheit&wind_speed_unit=mph";

    // Any answer from the server returns here, errors included, so check ok.
    // No answer at all throws.
    var r = v3.http.get(url, { timeout: 10000 });
    if (!r.ok) throw new Error("the server answered " + r.status);
    return JSON.parse(r.body).current;
}

function row(label, value) {
    v3.console.println("|07" + v3.util.padRight(label, 14) + "|15" + value);
}

function main() {
    v3.console.clear();
    if (v3.args.length < 3) {
        v3.console.println("|12This door needs a latitude, a longitude and a place name.");
        return;
    }
    v3.console.println("|09=== |15Weather in " + v3.args[2] + " |09===");
    v3.console.println("");
    v3.console.print("|08Asking the weather service...");

    var fahrenheit = v3.args[3] === "F";
    var now;
    try {
        now = fetchWeather(v3.args[0], v3.args[1], fahrenheit);
    } catch (e) {
        // e.code is "not_allowed" when allowed_hosts lacks the server, and
        // "connect", "timeout" or "network" when it could not be reached.
        v3.console.write("\r\x1b[K");
        v3.console.println(e.code === "not_allowed"
            ? "|12The sysop has not allowed this door to reach " + SERVER + "."
            : "|12The weather is unavailable right now. Try again later.");
        return;
    }

    v3.console.write("\r\x1b[K");
    row("Sky:", SKY[now.weather_code] || "Unknown");
    row("Temperature:", Number(now.temperature_2m) + (fahrenheit ? " F" : " C"));
    row("Humidity:", Number(now.relative_humidity_2m) + "%");
    row("Wind:", Number(now.wind_speed_10m) + (fahrenheit ? " mph" : " km/h"));
    v3.console.println("");
    v3.console.println("|08Weather data by Open-Meteo.com");
}

main();
v3.console.println("");
v3.console.pause();
