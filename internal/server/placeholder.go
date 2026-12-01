package server

// placeholderSVG stands in for a cover that has not been cached yet. It draws
// a record rather than a broken-image glyph, so a missing cover still reads as
// part of the cabinet instead of as a failure.
const placeholderSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 600 600" role="img" aria-label="No cover art available">
  <rect width="600" height="600" fill="#120E0C"/>
  <circle cx="300" cy="300" r="176" fill="none" stroke="#241C17" stroke-width="26"/>
  <circle cx="300" cy="300" r="176" fill="none" stroke="#2E241D" stroke-width="2"/>
  <circle cx="300" cy="300" r="52" fill="none" stroke="#FFA94D" stroke-width="9"/>
  <circle cx="300" cy="300" r="9" fill="#FFA94D"/>
</svg>`
