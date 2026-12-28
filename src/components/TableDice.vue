<script setup>
import { onMounted, onUnmounted, ref, watch } from 'vue'

const props = defineProps({ dice: Array, replayProgress: Number })
const canvas = ref(null)
const faces = [
  [0, 0],
  [0, 90],
  [90, 0],
  [-90, 0],
  [0, -90],
  [180, 0],
].map(([x, y]) => new DOMMatrix().rotate(x, y, 0))

const diagonal = [
  [-28, -28],
  [28, 28],
]
const corners = [...diagonal, [-28, 28], [28, -28]]
const dots = [
  [[0, 0]],
  diagonal,
  [...diagonal, [0, 0]],
  corners,
  [...corners, [0, 0]],
  [...corners, [-28, 0], [28, 0]],
]

// Project a solid 82px cube and round its silhouette by 9px in screen space.
// Adjacent sides share vertices; their rounded strokes fill the entire bevel.
function drawCube(ctx, rotation, fast) {
  const visible = faces
    .map((face, i) => ({ m: rotation.multiply(face), i }))
    .filter(({ m }) => m.m33 > 0.0001)
    .sort((a, b) => a.m.m33 - b.m.m33)
  ctx.lineWidth = 18
  ctx.lineJoin = 'round'
  for (const { m } of visible) {
    ctx.beginPath()
    for (const [x, y] of [
      [-41, -41],
      [41, -41],
      [41, 41],
      [-41, 41],
    ]) {
      ctx.lineTo(x * m.m11 + y * m.m21 + 41 * m.m31, x * m.m12 + y * m.m22 + 41 * m.m32)
    }
    ctx.closePath()
    const light = 78 + 19 * m.m33 - 5 * m.m31 - 7 * m.m32
    ctx.fillStyle = ctx.strokeStyle = 'hsl(215 12% ' + light + '%)'
    ctx.stroke()
    ctx.fill()
  }
  for (const { m, i } of visible) {
    ctx.save()
    ctx.transform(m.m11, m.m12, m.m21, m.m22, 50 * m.m31, 50 * m.m32)
    const sheen = ctx.createRadialGradient(-10, -12, 5, 0, 0, 50)
    sheen.addColorStop(0, '#ffffffaa')
    sheen.addColorStop(1, '#ffffff00')
    ctx.fillStyle = sheen
    ctx.fillRect(-41, -41, 82, 82)
    ctx.fillStyle = '#25272b'
    if (fast && i >= 3) {
      ctx.font = 'bold 23px sans-serif'
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      ctx.fillStyle = i === 5 ? '#248857' : '#5241bd'
      ctx.fillText(i === 5 ? 'ЭКС' : 'БУС', 0, 0)
    } else
      for (const [x, y] of dots[i]) {
        ctx.beginPath()
        ctx.arc(x, y, 10.5, 0, Math.PI * 2)
        ctx.fill()
      }
    ctx.restore()
  }
}

let frame
let stopWatching
onMounted(() => {
  const el = canvas.value
  const ctx = el.getContext('2d')
  const scale = Math.min(
    4,
    Math.max(1, (el.getBoundingClientRect().width / 360) * window.devicePixelRatio),
  )
  el.width = Math.round(360 * scale)
  el.height = Math.round(340 * scale)
  ctx.scale(scale, scale)
  const reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches
  const start = performance.now()
  function draw(now) {
    ctx.clearRect(0, 0, 360, 340)
    let moving = false
    props.dice.forEach((value, i) => {
      const t = reduced ? 1 : Math.max(0, Math.min(1, (now - start - i * 55) / 850))
      moving ||= t < 1
      const remaining = (1 - t) ** 2
      const bounce = Math.max(0, (t - 0.68) / 0.32)
      const height = t < 0.68 ? 87 * (1 - (t / 0.68) ** 2) : 11 * 4 * bounce * (1 - bounce)
      const direction = i ? 1 : -1
      const rotation = new DOMMatrix()
        .rotate(360 * remaining, direction * 270 * remaining, direction * 65 * remaining)
        .multiply(faces[value - 1].inverse())
      ctx.save()
      if (props.dice.length === 3) {
        ctx.translate(180 + (i - 1) * 108, 200 + (i === 1 ? 22 : -18) - height)
        ctx.scale(0.74, 0.74)
      } else ctx.translate(180 + direction * (66 + 21 * remaining), 200 + direction * 25 - height)
      ctx.globalAlpha = Math.min(1, t * 9)
      drawCube(ctx, rotation, i === 2)
      ctx.restore()
    })
    if (moving && props.replayProgress == null) frame = requestAnimationFrame(draw)
  }
  if (props.replayProgress == null) draw(start)
  else
    stopWatching = watch(
      () => props.replayProgress,
      (progress) => draw(start + progress * 1150),
      { immediate: true },
    )
})
onUnmounted(() => {
  stopWatching?.()
  cancelAnimationFrame(frame)
})
</script>

<template>
  <canvas
    ref="canvas"
    class="TableGeneratorDices"
    role="img"
    :aria-label="
      dice.map((n, i) => (i === 2 && n > 3 ? (n === 6 ? 'Экспресс' : 'Автобус') : n)).join(':')
    "
  ></canvas>
</template>

<style scoped>
.TableGeneratorDices {
  position: absolute;
  left: 188px;
  top: 132px;
  width: 360px;
  height: 340px;
  z-index: 6;
  pointer-events: none;
  filter: drop-shadow(0 6px 7px #0005);
}
</style>
