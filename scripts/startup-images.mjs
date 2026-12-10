// iOS start screens (public/startup): brand orange, the mark in the middle
// (120pt), for every iPhone and iPad size. Prints the <link> tags for
// index.html, then the CSS that puts the page's own start screen's mark in
// the same place (index.html's <style>). Needs Playwright (e.g. run from a Keston UI checkout):
//   node scripts/startup-images.mjs public/brand/social-splash.svg public/startup
import { chromium } from 'playwright'
import { readFileSync, writeFileSync } from 'node:fs'
const [svgPath, outDir] = process.argv.slice(2)
const svg = readFileSync(svgPath, 'utf8')
// CSS width × height, pixel ratio (portrait).
const devices = [
  [440, 956, 3], [402, 874, 3], [420, 912, 3], [430, 932, 3], [393, 852, 3], [428, 926, 3], [390, 844, 3],
  [375, 812, 3], [414, 896, 3], [414, 896, 2], [375, 667, 2], [414, 736, 3], [320, 568, 2],
  [1032, 1376, 2], [1024, 1366, 2], [834, 1210, 2], [834, 1194, 2], [820, 1180, 2], [834, 1112, 2], [810, 1080, 2], [768, 1024, 2], [744, 1133, 2],
]
const browser = await chromium.launch()
const links = []
const css = []
for (const [w, h, dpr] of devices) {
  for (const landscape of w >= 744 ? [false, true] : [false]) {
    const [vw, vh] = landscape ? [h, w] : [w, h]
    const page = await browser.newPage({ viewport: { width: vw, height: vh }, deviceScaleFactor: dpr })
    await page.setContent(`<body style="margin:0;height:100vh;display:grid;place-items:center;background:#D9531E"><div style="width:120px;height:120px">${svg.replace('<svg ', '<svg width="120" height="120" ')}</div></body>`)
    const name = `${vw * dpr}x${vh * dpr}.png`
    writeFileSync(`${outDir}/${name}`, await page.screenshot())
    await page.close()
    css.push(`@media (device-width: ${w}px) and (device-height: ${h}px) and (orientation: ${landscape ? 'landscape' : 'portrait'}) { #splash svg { translate: 0 calc((100vh - ${landscape ? w : h}px) / 2); } }`)
    links.push(`    <link rel="apple-touch-startup-image" media="(device-width: ${w}px) and (device-height: ${h}px) and (-webkit-device-pixel-ratio: ${dpr}) and (orientation: ${landscape ? 'landscape' : 'portrait'})" href="/startup/${name}" />`)
  }
}
await browser.close()
console.log(links.join('\n'))
console.log([...new Set(css)].join('\n'))
