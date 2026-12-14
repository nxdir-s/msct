# App icon

msct's app icon is original artwork made for msct. The design lives on the owner's
"msct app icon" Claude Design canvas; the files here are its approved export.

- `msct.svg`: the master, a 1024 x 1024 canvas on Apple's icon grid (an 824 px body at
  offset 100, corner radius 185, the drop shadow inside the canvas). It feeds the 32@2x,
  128, 128@2x, 256, 256@2x, 512 and 512@2x images.
- `msct-small.svg`: the variant drawn to read at small sizes. It feeds the 16, 16@2x and 32
  images.
- `AppIcon.icns`: generated from the two SVGs and checked in, so `task app` needs no extra
  tools. `packaging/Info.plist` names it (`CFBundleIconFile`).

Re-run `task icon` after editing an SVG; it needs `rsvg-convert` (Homebrew:
`brew install librsvg`).
