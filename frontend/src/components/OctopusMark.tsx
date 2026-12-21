import React, { useId } from "react";

export function OctopusMark({
  width = 24,
  height = 24,
  ...props
}: React.SVGProps<SVGSVGElement>) {
  const maskId = useId();
  return (
    <svg width={width} height={height} viewBox="0 0 100 100" aria-hidden="true" {...props}>
      <defs>
        <mask id={maskId}>
          <rect width="100" height="100" fill="#fff" />
          <rect x="0" y="37.8" width="100" height="6.9" fill="#000" />
          <ellipse cx="36.7" cy="42.2" rx="6.6" ry="8.1" fill="#fff" />
          <ellipse cx="63.3" cy="42.2" rx="6.6" ry="8.1" fill="#fff" />
          <ellipse cx="36.7" cy="42.2" rx="4.6" ry="6.1" fill="#000" />
          <ellipse cx="63.3" cy="42.2" rx="4.6" ry="6.1" fill="#000" />
        </mask>
      </defs>
      <g mask={`url(#${maskId})`}>
        <circle cx="50" cy="39.5" r="35.4" fill="currentColor" />
        <path
          d="M 30.7 64.8 Q 28.7 79.8 16.1 76.8 M 69.3 64.8 Q 71.3 79.8 83.9 76.8"
          fill="none"
          stroke="currentColor"
          strokeWidth="11"
          strokeLinecap="round"
        />
        <path
          d="M 43 67.3 Q 42.6 90.7 34.2 90 M 57 67.3 Q 57.4 90.7 65.8 90"
          fill="none"
          stroke="currentColor"
          strokeWidth="11.6"
          strokeLinecap="round"
        />
      </g>
    </svg>
  );
}
