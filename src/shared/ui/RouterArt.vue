<template>
  <svg aria-hidden="true" viewBox="0 0 360 180" class="block h-full w-full">
    <defs>
      <radialGradient id="aura">
        <stop stop-color="#bada7d" stop-opacity=".55" />
        <stop offset="1" stop-color="#bada7d" stop-opacity="0" />
      </radialGradient>
      <linearGradient id="rim" x2="1" y2=".2">
        <stop stop-color="#9fb18a" />
        <stop offset=".52" stop-color="#e2ebd1" />
        <stop offset=".55" stop-color="#8c9f7d" />
        <stop offset="1" stop-color="#566a46" />
      </linearGradient>
      <linearGradient id="face" x1="0" x2=".95" y1=".1" y2="1">
        <stop stop-color="#fff" />
        <stop offset=".64" stop-color="#e5eadc" />
        <stop offset="1" stop-color="#bacaa4" />
      </linearGradient>
      <linearGradient id="antenna">
        <stop stop-color="#95ac81" />
        <stop offset=".4" stop-color="#f8faf5" />
        <stop offset="1" stop-color="#c3d4b0" />
      </linearGradient>
    </defs>
    <ellipse cx="180" cy="107" rx="178" ry="78" fill="url(#aura)" />
    <g fill="none" stroke="#b7d48b">
      <ellipse
        v-for="i in 5"
        :key="i"
        cx="180"
        cy="116"
        :rx="80 + 23 * i"
        :ry="24 + 9 * i"
        :opacity="0.34 - 0.06 * i"
        stroke-dasharray="2 4"
      />
    </g>
    <path d="M75 132 180 89l105 40-105 36z" fill="#101e10" opacity=".58" />
    <g fill="url(#antenna)" stroke="#e4eed6" stroke-opacity=".42">
      <rect x="106" y="21" width="9" height="80" rx="4.5" transform="rotate(-13 110 91)" />
      <rect x="167" y="5" width="9" height="84" rx="4.5" />
      <rect x="242" y="19" width="9" height="79" rx="4.5" transform="rotate(13 246 90)" />
    </g>
    <path fill="url(#rim)" d="M78 99h204v19q0 7-10 10l-81 27q-11 4-23 0l-81-27q-9-3-9-10z" />
    <path
      fill="url(#face)"
      stroke="#eff5e2"
      d="M87 92 169 66q10-3 21 0l82 26q21 7 0 15l-83 28q-10 3-20 0l-82-28q-19-7 0-15Z"
    />
    <g
      stroke="currentColor"
      stroke-linecap="round"
      fill="none"
      stroke-width="4"
      class="text-[#839674]"
      transform="translate(180,101) scale(1,.55)"
    >
      <path d="M-21-5q21-20 42 0M-13 3q13-12 26 0M-5 11q5-4 10 0" />
    </g>
    <g transform="translate(135 132) skewY(18)">
      <circle v-for="n in 4" :key="n" :cx="7 * n" r="1.85" fill="#455938" />
      <circle v-for="n in 3" :key="n" :cx="7 * n" r="1.45" fill="#bafa85" />
    </g>
    <path
      v-for="n in 10"
      :key="n"
      :d="'M' + (210 + n * 4) + ' ' + (132 - n * 1.35) + 'v7'"
      stroke="#455939"
      stroke-linecap="round"
      stroke-width="1.7"
    />
  </svg>
</template>
