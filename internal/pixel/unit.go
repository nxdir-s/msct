package pixel

import "math"

// unitFloor is the smallest length a row is divided by, so that a flat row
// becomes zeros and not a division by zero.
const unitFloor float64 = 1e-6

// Unit takes the mean off row and scales it to length one, in place, so
// that the Dot of two such rows is their correlation. A flat row becomes all
// zeros. In numpy terms:
//
//	a = a - a.mean(); a / max(norm(a), 1e-6)
func Unit(row []float32) {
	if len(row) == 0 {
		return
	}

	sum := 0.0

	for i := range row {
		sum += float64(row[i])
	}

	mean := sum / float64(len(row))
	squares := 0.0

	for i := range row {
		d := float64(row[i]) - mean
		squares += d * d
	}

	norm := math.Max(math.Sqrt(squares), unitFloor)

	for i := range row {
		row[i] = float32((float64(row[i]) - mean) / norm)
	}
}

// Dot is the dot product of a and b over the shorter of the two.
func Dot(a, b []float32) float32 {
	n := min(len(a), len(b))
	sum := 0.0

	for i := range n {
		sum += float64(a[i]) * float64(b[i])
	}

	return float32(sum)
}
