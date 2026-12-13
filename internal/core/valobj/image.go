package valobj

// Frame is one picture of the game: exactly the client-area pixels of the
// game window, with no title bar, no window shadow and no cursor.
//
// Pixels are 8 bits per channel in the sRGB colour space, stored as B, G, R,
// A (BGRA), row by row from the top left. The pixel at (x, y) starts at
// Pix[y*Stride+x*4]. Stride is the number of bytes from one row to the next
// and may be larger than Width*4.
//
// The readers take the UI scale from Height (the game draws its interface on
// a 1024x768 design area), so a Frame that is not the exact client area
// breaks them. Producing one is domain.GameWindow's job.
type Frame struct {
	Pix    []uint8
	Stride int
	Width  int
	Height int

	// Scale is the capture scale: frame pixels per point of the window on
	// screen. It is 1 when the capture is at point resolution and 2 at a
	// Retina display's backing resolution, which is what Nexon's client
	// draws at: a 1366x768 window there is 2732x1536 game pixels.
	Scale float64
}

// Gray is an 8-bit single-channel image, row by row from the top left. The
// pixel at (x, y) is Pix[y*Stride+x].
type Gray struct {
	Pix    []uint8
	Stride int
	Width  int
	Height int
}

// Plane is a single-channel float32 image for intermediate results
// (brightness, correlation, blurred pictures), row by row from the top left.
// The value at (x, y) is Pix[y*Stride+x].
type Plane struct {
	Pix    []float32
	Stride int
	Width  int
	Height int
}
