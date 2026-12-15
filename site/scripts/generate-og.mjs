import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { renderLogoSvg } from './brand-mark.mjs';

const __dirname = dirname(fileURLToPath(import.meta.url));
const OUT_PATH = resolve(__dirname, '../public/og-default.png');

const WIDTH = 1200;
const HEIGHT = 630;

function findChromeBinary() {
  const candidates = [
    process.env.CHROME_PATH,
    'google-chrome',
    'google-chrome-stable',
    'chromium',
    'chromium-browser',
    '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
    '/Applications/Chromium.app/Contents/MacOS/Chromium',
  ].filter(Boolean);

  for (const bin of candidates) {
    if (bin.startsWith('/')) {
      if (existsSync(bin)) return bin;
      continue;
    }
    try {
      const resolved = execFileSync('which', [bin], {
        encoding: 'utf8',
        stdio: ['ignore', 'pipe', 'ignore'],
      }).trim();
      if (resolved) return resolved;
    } catch {
      // Try next candidate
    }
  }
  throw new Error(
    'Could not find Chrome/Chromium binary. Install Google Chrome/Chromium or set CHROME_PATH.'
  );
}

function buildHtml() {
  const logoSvg = renderLogoSvg(40).trim();
  // Chrome opens a temporary file, so embed the same ES module the homepage uses.
  const jent = readFileSync(new URL('../src/components/jent/jent.js', import.meta.url), 'base64');

  return `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <link rel="preconnect" href="https://fonts.googleapis.com" />
  <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin />
  <link
    href="https://fonts.googleapis.com/css2?family=DM+Sans:opsz,wght@9..40,400;9..40,500&family=JetBrains+Mono:wght@400;500;600&family=Space+Grotesk:wght@600;700&display=swap"
    rel="stylesheet"
  />
  <style>
    *, *::before, *::after {
      box-sizing: border-box;
      margin: 0;
      padding: 0;
    }

    html, body {
      width: ${WIDTH}px;
      height: ${HEIGHT}px;
      overflow: hidden;
      background: #0b0e12;
      color: #eef3f8;
      -webkit-font-smoothing: antialiased;
      text-rendering: geometricPrecision;
    }

    .card {
      position: relative;
      width: ${WIDTH}px;
      height: ${HEIGHT}px;
      display: flex;
      flex-direction: column;
      justify-content: space-between;
      padding: 60px 76px 52px;
    }

    /* Subtle schematic corner registration marks */
    .reg {
      position: absolute;
      width: 14px;
      height: 14px;
      pointer-events: none;
    }
    .reg::before, .reg::after {
      content: '';
      position: absolute;
      background: #283543;
    }
    .reg-tl { top: 26px; left: 26px; }
    .reg-tl::before { top: 0; left: 0; width: 14px; height: 1px; }
    .reg-tl::after  { top: 0; left: 0; width: 1px; height: 14px; }

    .reg-tr { top: 26px; right: 26px; }
    .reg-tr::before { top: 0; right: 0; width: 14px; height: 1px; }
    .reg-tr::after  { top: 0; right: 0; width: 1px; height: 14px; }

    .reg-bl { bottom: 26px; left: 26px; }
    .reg-bl::before { bottom: 0; left: 0; width: 14px; height: 1px; }
    .reg-bl::after  { bottom: 0; left: 0; width: 1px; height: 14px; }

    .reg-br { bottom: 26px; right: 26px; }
    .reg-br::before { bottom: 0; right: 0; width: 14px; height: 1px; }
    .reg-br::after  { bottom: 0; right: 0; width: 1px; height: 14px; }

    /* Asymmetric editorial split */
    .main {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 24px;
      flex: 1;
      min-height: 0;
    }

    .copy {
      display: flex;
      flex-direction: column;
      justify-content: space-between;
      height: 100%;
      max-width: 610px;
      padding: 4px 0 18px;
    }

    .brand {
      display: inline-flex;
      align-items: center;
      gap: 14px;
    }

    .brand svg {
      display: block;
      width: 40px;
      height: 40px;
      flex-shrink: 0;
    }

    .wordmark {
      font-family: 'Space Grotesk', system-ui, sans-serif;
      font-size: 28px;
      font-weight: 600;
      letter-spacing: -0.025em;
      color: #eef3f8;
      line-height: 1;
    }

    .headline-block {
      margin-top: auto;
      margin-bottom: auto;
      padding-top: 10px;
    }

    h1 {
      font-family: 'Space Grotesk', system-ui, sans-serif;
      font-size: 68px;
      font-weight: 600;
      line-height: 1.04;
      letter-spacing: -0.032em;
      color: #eef3f8;
    }

    h1 .accent-dot {
      color: #2dd4bf;
    }

    .subline {
      margin-top: 22px;
      font-family: 'DM Sans', system-ui, sans-serif;
      font-size: 23px;
      font-weight: 400;
      line-height: 1.45;
      color: #a9b6c5;
      white-space: nowrap;
    }

    .visual {
      display: flex;
      align-items: center;
      justify-content: center;
      width: 480px;
      height: 390px;
      flex-shrink: 0;
      margin-right: -24px;
      margin-top: -6px;
    }

    #mascot {
      width: 480px;
      height: 390px;
      display: block;
    }

    /* Minimal hairline footer rail */
    .footer {
      display: flex;
      align-items: center;
      justify-content: space-between;
      border-top: 1px solid #202a35;
      padding-top: 20px;
    }

    .domain {
      font-family: 'JetBrains Mono', ui-monospace, monospace;
      font-size: 20px;
      font-weight: 500;
      letter-spacing: -0.01em;
      color: #2dd4bf;
    }

    .meta {
      font-family: 'JetBrains Mono', ui-monospace, monospace;
      font-size: 17px;
      font-weight: 400;
      color: #8494a6;
      display: inline-flex;
      align-items: center;
      gap: 14px;
    }

    .meta-sep {
      color: #314050;
    }
  </style>
</head>
<body>
  <div class="card">
    <span class="reg reg-tl"></span>
    <span class="reg reg-tr"></span>
    <span class="reg reg-bl"></span>
    <span class="reg reg-br"></span>

    <div class="main">
      <div class="copy">
        <div class="brand">
          ${logoSvg}
          <span class="wordmark">gojent</span>
        </div>

        <div class="headline-block">
          <h1>Agents as<br />ordinary Go code<span class="accent-dot">.</span></h1>
          <p class="subline">Stdlib-only core. Typed tools. Fail-closed policies.</p>
        </div>
      </div>

      <div class="visual">
        <canvas id="mascot" width="960" height="780"></canvas>
      </div>
    </div>

    <div class="footer">
      <span class="domain">gojent.com</span>
      <span class="meta">
        <span>github.com/ijaidev/gojent</span>
        <span class="meta-sep">/</span>
        <span>Apache-2.0</span>
      </span>
    </div>
  </div>
  <script type="module">
    import { drawJent, gestures } from 'data:text/javascript;base64,${jent}';

    const canvas = document.getElementById('mascot');
    const ctx = canvas.getContext('2d');
    ctx.scale(2, 2);
    drawJent(ctx, {
      cx: 238, cy: 167, size: 316, theme: 'dark', autoIdle: false, shadow: false,
      ...gestures.wave()(0.32),
    });
  </script>
</body>
</html>`;
}

const chromeBin = findChromeBinary();
const workDir = mkdtempSync(join(tmpdir(), 'gojent-og-'));
const htmlPath = join(workDir, 'og.html');

try {
  writeFileSync(htmlPath, buildHtml(), 'utf8');
  mkdirSync(dirname(OUT_PATH), { recursive: true });

  execFileSync(
    chromeBin,
    [
      '--headless=new',
      '--no-sandbox',
      '--disable-setuid-sandbox',
      '--disable-dev-shm-usage',
      '--disable-gpu',
      '--hide-scrollbars',
      '--force-device-scale-factor=1',
      `--window-size=${WIDTH},${HEIGHT}`,
      '--virtual-time-budget=6000',
      `--screenshot=${OUT_PATH}`,
      `file://${htmlPath}`,
    ],
    { stdio: ['ignore', 'pipe', 'pipe'] }
  );

  const bytes = statSync(OUT_PATH).size;
  console.log(`Generated ${OUT_PATH} (${bytes} bytes, ${WIDTH}x${HEIGHT})`);
} finally {
  rmSync(workDir, { recursive: true, force: true });
}
