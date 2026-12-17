---
title: "NPZ to PNG converter"
linkTitle: "npz2png"
description: "The flags and behaviour of tools/npz2png, the msct tool that converts the uint8 arrays of a NumPy .npz file to lossless PNG files the Go build reads, without unpickling anything."
keywords:
  - msct
  - npz2png
  - numpy
  - png
weight: 700
---

# NPZ to PNG converter

This page lists the flags of `tools/npz2png` and what it writes.
The tool converts the `uint8` arrays of a NumPy `.npz` file to PNG files without loss, so that the Go build can read them with `image/png`.

## Synopsis

```sh
GOOS=darwin go run ./tools/npz2png [flags] FILE.npz...
```

Without a file, it prints its usage and exits with 2.

## Flags

| Flag | Type | Default | Meaning |
|---|---|---|---|
| `-o` | string | empty | The folder to write the PNGs to. Empty: next to each `.npz` |
| `-bgr` | bool | false | 3- and 4-channel arrays are stored B, G, R(, A) |

`-bgr` takes three- and four-channel arrays as B, G, R(, A), OpenCV's order.

## Output

- Each array becomes `DIR/<file>.<array>.png`.
  `-o DIR` says where, and by default it's beside the `.npz`.
- Only C-ordered `uint8` arrays are supported.
- The tool parses the NPY header itself, and no array is ever unpickled or executed.

## Example

```sh
GOOS=darwin go run ./tools/npz2png assets/filter_bar.npz    # writes assets/filter_bar.bar.png
```

> [!WARNING]
> The example is how `assets/filter_bar.bar.png` was made, once.
> That PNG is checked in and embedded, so running the example rewrites a tracked file.
> `TestFilterBarAsset` holds its pixels to the array's bytes.

## Source files

- `tools/npz2png/main.go`
- `assets/filter_bar.npz`
- `assets/filter_bar.bar.png`
