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
- `msct.ico`: the Windows icon, generated from the same two SVGs and checked in, so
  `task exe` needs no extra tools. It holds seven PNG-compressed pictures: 16, 24 and 32 px
  from `msct-small.svg`, 48, 64, 128 and 256 px from `msct.svg`. `tools/winres` packs it
  (`task ico`) and puts it in `msct.exe` as the group icon Explorer shows (`task exe`). The
  master keeps Apple's grid, so the Windows icon has the same margin around its body.

Re-run `task icon` and `task ico` after editing an SVG; both need `rsvg-convert` (Homebrew:
`brew install librsvg`).
