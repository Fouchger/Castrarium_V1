// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// src/components/Common/ProgressCircle/index.tsx (read in full this session), commit
// 66153957142510de2e3a79012322ae67f95c824a. Originally licensed under MIT.
// Ported/modified on 2026-12-18. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: Tailwind utility classes (text-green-500/text-yellow-500/text-red-500/
// text-red-600/text-gray-300) replaced with this app's own CSS classes -- see the matching
// rules in index.css, reusing the same red already used for status-pill-declined -- since this
// app has no Tailwind.
import { useEffect, useRef } from 'react'

export function ProgressCircle({ progress = 0, useHeatLevel, className }: { progress?: number; useHeatLevel?: boolean; className?: string }) {
  const ref = useRef<SVGCircleElement>(null)

  let colorClass = ''
  let emptyColorClass = 'progress-circle-empty'

  if (useHeatLevel) {
    colorClass = 'progress-circle-good'
    if (progress <= 50) {
      colorClass = 'progress-circle-warn'
    }
    if (progress <= 10) {
      colorClass = 'progress-circle-bad'
    }
    if (progress === 0) {
      emptyColorClass = 'progress-circle-empty-bad'
    }
  }

  useEffect(() => {
    if (ref.current) {
      const radius = ref.current.r.baseVal.value
      const circumference = radius * 2 * Math.PI
      const offset = circumference - (progress / 100) * circumference
      ref.current.style.strokeDashoffset = `${offset}`
      ref.current.style.strokeDasharray = `${circumference} ${circumference}`
    }
  })

  return (
    <svg className={`progress-circle ${colorClass} ${className ?? ''}`} viewBox="0 0 24 24">
      <circle className={`${emptyColorClass} progress-circle-track`} stroke="currentColor" strokeWidth="3" fill="transparent" r="10" cx="12" cy="12" />
      <circle ref={ref} className="progress-circle-fill" stroke="currentColor" strokeWidth="3" fill="transparent" r="10" cx="12" cy="12" />
    </svg>
  )
}
