"use strict"
function limit(scale) { return Math.floor((100 + scale) / 2) - 12 }
function clampOffset(scale, offset) {
  return Math.min(limit(scale), Math.max(-limit(scale), Math.round(offset)))
}
function horizontal(side) { return side === "left" || side === "right" }

function screens(layout, local, other, width, height) {
  const {side, scale, offset} = layout
  const row = horizontal(side)
  const aspect = s => s?.width > 0 && s?.height > 0 ? s.width / s.height : 16 / 9
  const box = (s, k) => row ? {w: aspect(s) * k, h: k} : {w: k, h: k / aspect(s)}
  const a = box(local, 1), b = box(other, scale / 100)
  const start = (1 - scale / 100) / 2 + offset / 100
  const length = Math.max(1, start + scale / 100) - Math.min(0, start)
  const gap = row ? 20 : 14
  const rawW = row ? a.w + b.w : length
  const rawH = row ? length : a.h + b.h
  const factor = Math.max(1, Math.min((width - 64 - (row ? gap : 0)) / rawW,
    (height - (row ? 80 : 46 + gap)) / rawH, row ? 172 : 285))
  const x = (width - rawW * factor - (row ? gap : 0)) / 2
  const y = (height - rawH * factor - (row ? 0 : gap)) / 2 - (row ? 8 : 0)
  const win = {w: b.w * factor, h: b.h * factor}, mac = {w: a.w * factor, h: a.h * factor}
  if (row) {
    mac.x = side === "left" ? x + win.w + gap : x
    win.x = side === "right" ? x + mac.w + gap : x
    mac.y = y - factor * Math.min(0, start)
    win.y = mac.y + factor * start
  } else {
    mac.y = side === "top" ? y + win.h + gap : y
    win.y = side === "bottom" ? y + mac.h + gap : y
    mac.x = x - factor * Math.min(0, start)
    win.x = mac.x + factor * start
  }
  return {mac, win}
}

function dragTo(mac, x, y, scale) {
  const dx = (x - mac.x - mac.w / 2) / mac.w
  const dy = (y - mac.y - mac.h / 2) / mac.h
  const row = Math.abs(dx) >= Math.abs(dy)
  const side = row ? (dx > 0 ? "right" : "left") : (dy > 0 ? "bottom" : "top")
  let value = (row ? dy : dx) * 100
  const edge = (100 - scale) / 2
  for (const anchor of [0, edge, -edge]) {
    if (Math.abs(value - anchor) < 4) { value = anchor; break }
  }
  return {side, offset: clampOffset(scale, value)}
}

if (typeof module !== "undefined") module.exports = {screens, limit, dragTo}
