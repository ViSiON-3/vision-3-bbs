// The web terminal page: xterm.js on a WebSocket, drawn as a VGA text screen.
//
// xterm.js records blinking text but draws it steady, and has no iCE colours
// (blink read as a bright background). The canvas over the terminal draws both.
'use strict';

(async () => {
  const COLS = 80, ROWS = 25, CELL_W = 8, CELL_H = 16;
  const FONT = '"IBM VGA"';
  const BLINK_MS = 267;     // half the VGA's blink period, near enough
  const PASTE_CHUNK = 1024; // the board refuses messages over 4096 bytes

  // The VGA palette in ANSI order, as the board loads it (OSC 4).
  const VGA = [
    '#000000', '#aa0000', '#00aa00', '#aa5500', '#0000aa', '#aa00aa', '#00aaaa', '#aaaaaa',
    '#555555', '#ff5555', '#55ff55', '#ffff55', '#5555ff', '#ff55ff', '#55ffff', '#ffffff',
  ];
  const NAMES = ['black', 'red', 'green', 'yellow', 'blue', 'magenta', 'cyan', 'white'];
  const theme = { background: VGA[0], foreground: VGA[7], cursor: VGA[7], cursorAccent: VGA[0] };
  NAMES.forEach((n, i) => {
    theme[n] = VGA[i];
    theme['bright' + n[0].toUpperCase() + n.slice(1)] = VGA[i + 8];
  });

  const $ = id => document.getElementById(id);
  const params = new URLSearchParams(location.search);
  const BAR = 40; // room for the status line under the screen
  const fit = () => Math.min(innerWidth / (COLS * CELL_W), (innerHeight - BAR) / (ROWS * CELL_H));
  // Cells are drawn at whole multiples of the font's size. A window too small
  // for the font at its own size gets that screen shrunk to fit.
  const scaleFor = () => Math.max(1, Math.floor(fit()));
  const shrinkFor = () => Math.min(1, Math.max(0.1, fit()));
  let scale = scaleFor();

  // Cells are measured when the terminal opens, so the font has to be there.
  await document.fonts.load(`${CELL_H}px ${FONT}`);

  const term = new Terminal({
    cols: COLS, rows: ROWS, scrollback: 0, theme,
    fontFamily: FONT, fontSize: CELL_H * scale, fontWeightBold: 'normal',
    lineHeight: 1, letterSpacing: 0,
    // Text on an opaque background gets subpixel (LCD) smoothing, which tints
    // the edges of every cell and shows as seams in solid blocks. term.css does
    // the same for the DOM renderer.
    allowTransparency: true,
    customGlyphs: false, // block characters from the font, not xterm's own
    cursorStyle: 'underline', cursorBlink: true,
  });
  term.open($('term'));

  let renderer = 'dom';
  if (params.get('renderer') !== 'dom') {
    try {
      const gl = new WebglAddon.WebglAddon();
      gl.onContextLoss(() => { gl.dispose(); $('renderer').textContent = 'dom'; });
      term.loadAddon(gl);
      renderer = 'webgl';
    } catch (e) {
      console.warn('WebGL is not available, drawing with the DOM renderer', e);
    }
  }
  $('renderer').textContent = renderer;

  // --- Blink and iCE colours ---

  const canvas = $('blink'), g = canvas.getContext('2d');
  let ice = false, hidden = false;

  const layOut = () => {
    // Whole pixels: centred on a half one, every row would blur into the next.
    const w = COLS * CELL_W * scale, h = ROWS * CELL_H * scale;
    const shrink = shrinkFor(), frame = $('frame').style;
    frame.width = w * shrink + 'px';
    frame.height = h * shrink + 'px';
    frame.marginTop = Math.max(0, Math.floor((innerHeight - BAR - h * shrink) / 2)) + 'px';
    frame.marginLeft = Math.max(0, Math.floor((innerWidth - w * shrink) / 2)) + 'px';
    // The terminal and the blink canvas shrink as one, so they stay aligned.
    $('screen').style.transform = shrink < 1 ? `scale(${shrink})` : '';
    const dpr = window.devicePixelRatio || 1;
    canvas.width = w * dpr;
    canvas.height = h * dpr;
    canvas.style.width = w + 'px';
    canvas.style.height = h + 'px';
    g.setTransform(dpr * scale, 0, 0, dpr * scale, 0, 0);
    g.font = `${CELL_H}px ${FONT}`;
    g.textBaseline = 'alphabetic';
  };

  const indexed = n => {
    if (n < 16) return VGA[n];
    if (n > 231) { const v = 8 + (n - 232) * 10; return `rgb(${v},${v},${v})`; }
    const c = n - 16, level = v => (v ? 55 + v * 40 : 0);
    return `rgb(${level(Math.floor(c / 36))},${level(Math.floor(c / 6) % 6)},${level(c % 6)})`;
  };
  const rgb = n => '#' + n.toString(16).padStart(6, '0');

  // The colours of a cell as [foreground, background].
  const colours = (cell, bright) => {
    let fg = cell.isFgRGB() ? rgb(cell.getFgColor())
      : indexed(cell.isFgDefault() ? 7 + (cell.isBold() ? 8 : 0)
        : cell.getFgColor() + (cell.isBold() && cell.getFgColor() < 8 ? 8 : 0));
    const n = cell.isBgDefault() ? 0 : cell.getBgColor();
    let bg = cell.isBgRGB() ? rgb(n) : indexed(bright && n < 8 ? n + 8 : n);
    return cell.isInverse() ? [bg, fg] : [fg, bg];
  };

  const ASCENT = 12; // the baseline of the VGA font, in rows from the top
  const draw = () => {
    g.clearRect(0, 0, COLS * CELL_W, ROWS * CELL_H);
    if (!ice && !hidden) return;
    const buf = term.buffer.active;
    let cell;
    for (let y = 0; y < ROWS; y++) {
      const line = buf.getLine(buf.viewportY + y);
      if (!line) continue;
      for (let x = 0; x < COLS; x++) {
        cell = line.getCell(x, cell);
        if (!cell || !cell.isBlink()) continue;
        const [fg, bg] = colours(cell, ice);
        g.fillStyle = bg;
        g.fillRect(x * CELL_W, y * CELL_H, CELL_W, CELL_H);
        if (ice && cell.getChars().trim()) {
          g.fillStyle = fg;
          g.fillText(cell.getChars(), x * CELL_W, y * CELL_H + ASCENT);
        }
      }
    }
  };

  const setIce = on => { ice = on; $('ice').checked = on; draw(); };
  $('ice').addEventListener('change', e => { setIce(e.target.checked); term.focus(); });
  // SyncTERM's private mode 33 switches between the two readings.
  term.parser.registerCsiHandler({ prefix: '?', final: 'h' }, p => { if (p.includes(33)) setIce(true); return false; });
  term.parser.registerCsiHandler({ prefix: '?', final: 'l' }, p => { if (p.includes(33)) setIce(false); return false; });

  term.onRender(draw);
  setInterval(() => { hidden = !hidden; if (!ice) draw(); }, BLINK_MS);
  layOut();
  addEventListener('resize', () => {
    scale = scaleFor();
    term.options.fontSize = CELL_H * scale;
    layOut();
    draw();
  });

  // --- The call ---

  let ws = null;
  const utf8 = new TextEncoder();
  const online = () => ws && ws.readyState === WebSocket.OPEN;

  const call = () => {
    const url = new URL('ws', location.href);
    url.protocol = location.protocol === 'https:' ? 'wss:' : 'ws:';
    url.search = '';
    term.reset();
    setIce(false);
    $('status').textContent = 'Calling';
    let answered = false;
    ws = new WebSocket(url);
    ws.binaryType = 'arraybuffer';
    ws.onopen = () => { answered = true; $('status').textContent = 'Connected'; term.focus(); };
    ws.onmessage = e => term.write(new Uint8Array(e.data));
    ws.onclose = () => {
      $('status').textContent = 'Disconnected';
      const why = answered ? 'Disconnected.' : 'The board did not answer.';
      term.write(`\x1b[0m\r\n${why} Press a key to call again.\r\n`);
    };
  };

  const send = bytes => {
    for (let i = 0; i < bytes.length; i += PASTE_CHUNK) ws.send(bytes.subarray(i, i + PASTE_CHUNK));
  };
  term.onData(s => {
    if (online()) send(utf8.encode(s));
    else if (ws.readyState === WebSocket.CLOSED) call();
  });
  term.onBinary(s => { if (online()) send(Uint8Array.from(s, c => c.charCodeAt(0))); });

  call();
})();
