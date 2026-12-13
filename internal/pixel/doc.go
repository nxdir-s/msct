// Package pixel is the image maths the readers need, done the way OpenCV
// and numpy do it: HSV and value, 8-connected components with statistics,
// bilinear sampling on a grid, area, linear and cubic resizing, Gaussian
// blur and unit-row correlation.
//
// It is a pure helper library outside the core: no I/O, no cgo, and it
// imports only the standard library and core/valobj, whose image types
// (Frame, Gray, Plane) it works on. core/domain is its main user, and an
// adapter may use it too.
//
// Every operation follows its OpenCV 4 routine, down to its fixed-point
// steps where it has any, because the readers' thresholds were tuned on
// OpenCV's numbers. The tests compare each one with outputs OpenCV itself
// produced (testdata/golden/pixel, written by
// tools/parity/pixel_goldens.py) within a tolerance the test states.
//
// A reader that looks at a whole window every few seconds keeps its working
// memory between looks: the functions ending in In or Into take the memory
// of an earlier result to write the next one in, and a Work keeps Label8's
// and Close's. They give the same answers to the bit as the plain functions.
//
// Later phases of docs/plan.md add what they need (the box blur and the
// integral image of the shape finder in Phase 5).
package pixel
