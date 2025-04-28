package main

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"math/big"
	"os"
	"sort"
	"time"
)

// Precision for big.Float operations.
const precision = 128

// Constants to avoid magic numbers.
const (
	four           = 4
	two            = 2
	defaultHeight  = 10
	defaultWorkers = 0 // 0 means use number of available CPUs
)

// ErrComplexRoots is returned when the quadratic has complex roots.
var ErrComplexRoots = errors.New("complex roots not included in calculation")

// HeightResult stores the calculation result for a specific height.
type HeightResult struct {
	Height                     int
	Count                      int
	Values                     []float64 // List of all algebraic values (roots)
	DuplicateCount             int       // Count of duplicate roots (gap == 0)
	SmallestGap                float64   // Smallest gap between adjacent algebraic numbers
	MedianGap                  float64   // Median gap between adjacent algebraic numbers
	LargestGap                 float64   // Largest gap between adjacent algebraic numbers
	SmallestGapExponent        float64   // T where SmallestGap = H^(-T)
	MedianGapExponent          float64   // T where MedianGap = H^(-T)
	LargestGapExponent         float64   // T where LargestGap = H^(-T)
	DegreeType                 string    // "rational" or "quadratic"
	RationalCount              int       // Count for rational numbers
	RationalValues             []float64 // List of all rational values
	RationalSmallestGap        float64   // Smallest gap between adjacent rational numbers
	RationalMedianGap          float64   // Median gap between adjacent rational numbers
	RationalLargestGap         float64   // Largest gap between adjacent rational numbers
	RationalSmallestGapExponent float64   // T where RationalSmallestGap = H^(-T)
	RationalMedianGapExponent   float64   // T where RationalMedianGap = H^(-T)
	RationalLargestGapExponent  float64   // T where RationalLargestGap = H^(-T)
}

// calculateRationalRoot computes the root of a linear equation px + q = 0.
func calculateRationalRoot(p, q int64) *big.Float {
	// For px + q = 0, the root is -q/p
	// Convert inputs to big.Float for 128-bit precision
	pf := new(big.Float).SetPrec(precision).SetInt64(p)
	qf := new(big.Float).SetPrec(precision).SetInt64(q)

	// Calculate -q
	negQ := new(big.Float).Neg(qf)

	// Calculate -q/p
	root := new(big.Float).Quo(negQ, pf)

	return root
}

// calculateRoots computes the roots of a quadratic equation ax^2 + bx + c = 0.
func calculateRoots(a, b, c int64) ([]*big.Float, error) {
	// Convert inputs to big.Float for 128-bit precision
	af := new(big.Float).SetPrec(precision).SetInt64(a)
	bf := new(big.Float).SetPrec(precision).SetInt64(b)
	cf := new(big.Float).SetPrec(precision).SetInt64(c)

	// Calculate discriminant: b^2 - 4ac
	bSquared := new(big.Float).Mul(bf, bf)
	fourAC := new(big.Float).Mul(af, cf)
	fourAC.Mul(fourAC, new(big.Float).SetInt64(four))
	discriminant := new(big.Float).Sub(bSquared, fourAC)

	// Check if discriminant is negative (complex roots)
	if discriminant.Sign() < 0 {
		return nil, ErrComplexRoots
	}

	// Calculate sqrt(discriminant)
	sqrtDisc := new(big.Float).Sqrt(discriminant)

	// Calculate -b
	negB := new(big.Float).Neg(bf)

	// Calculate 2a
	twoA := new(big.Float).Mul(af, new(big.Float).SetInt64(two))

	// First root: (-b + sqrt(b^2 - 4ac)) / (2a)
	root1 := new(big.Float).Add(negB, sqrtDisc)
	root1.Quo(root1, twoA)

	// Second root: (-b - sqrt(b^2 - 4ac)) / (2a)
	root2 := new(big.Float).Sub(negB, sqrtDisc)
	root2.Quo(root2, twoA)

	return []*big.Float{root1, root2}, nil
}

// calculateGapExponent calculates T where gap = height^(-T)
func calculateGapExponent(gap float64, height int) float64 {
	// If gap is 0, return infinity as exponent
	if gap == 0 {
		return math.Inf(1)
	}
	
	// Special case for height 1, where H^(-T) = 1^(-T) = 1 for any T
	// Instead, just return the negative log2 of the gap
	if height == 1 {
		return -math.Log2(gap)
	}
	
	// T = -log_H(gap) = -ln(gap)/ln(H)
	return -math.Log(gap) / math.Log(float64(height))
}

// calculateGaps calculates the smallest, median, and largest gaps between sorted values,
// and counts duplicate values (gaps of zero)
func calculateGaps(values []float64) (smallest, median, largest float64, duplicateCount int) {
	if len(values) < 2 {
		return 0, 0, 0, 0
	}

	// Calculate gaps between adjacent values
	gaps := make([]float64, len(values)-1)
	for i := 0; i < len(values)-1; i++ {
		gaps[i] = values[i+1] - values[i]
		// Count duplicates (gap == 0)
		if gaps[i] == 0 {
			duplicateCount++
		}
	}

	// Sort the gaps to find smallest, median, and largest
	sort.Float64s(gaps)

	for i := 0; i < len(gaps); i++ {
		if gaps[i] != 0 {
	        smallest = gaps[i]
		    break
		}
	}
	largest = gaps[len(gaps)-1]

	// Calculate median
	if len(gaps)%2 == 0 {
		// Even number of gaps
		median = (gaps[len(gaps)/2-1] + gaps[len(gaps)/2]) / 2
	} else {
		// Odd number of gaps
		median = gaps[len(gaps)/2]
	}

	return smallest, median, largest, duplicateCount
}

// processRationalHeight calculates the gaps for rational numbers at a specific height.
func processRationalHeight(height int) (count int, values []float64, smallest, median, largest float64, duplicateCount int) {
	// Pre-allocate the slice with an estimated capacity
	// Rough estimate: for height h, we have about h*(2h+1) linear equations with rational roots
	estimatedCapacity := 2 * height * height
	values = make([]float64, 0, estimatedCapacity)

	// For each height, iterate through possible coefficient combinations
	// where p != 0, q != 0, and both range from -H to H
	for p := int64(-height); p <= int64(height); p++ {
		// Skip if p == 0 (would result in division by zero)
		if p == 0 {
			continue
		}

		for q := int64(-height); q <= int64(height); q++ {
			// Skip if q == 0 (would result in a trivial equation 0 = 0)
			if q == 0 {
				continue
			}

			// Calculate the root of the linear equation
			root := calculateRationalRoot(p, q)

			// Store the actual rational value
			rootFloat, _ := root.Float64()
			values = append(values, rootFloat)
			count++
		}
	}

	// Sort the values to calculate gaps
	sort.Float64s(values)

	// Calculate gaps between adjacent values
	if len(values) >= 2 {
		smallest, median, largest, duplicateCount = calculateGaps(values)
	}

	return count, values, smallest, median, largest, duplicateCount
}

// processQuadraticHeight calculates the gaps for quadratic algebraic numbers at a specific height.
func processQuadraticHeight(height int) (count int, values []float64, smallest, median, largest float64, duplicateCount int) {
	// Pre-allocate the slice with an estimated capacity
	// Rough estimate: for height h, we have about h*(2h+1)*(2h) quadratics with real roots
	// Each quadratic has 2 roots, so roughly 4*h^3 distances
	estimatedCapacity := 4 * height * height * height
	values = make([]float64, 0, estimatedCapacity)

	// For each height, iterate through possible coefficient combinations
	// where a > 0, c != 0, and b ranges from -H to H
	for a := int64(1); a <= int64(height); a++ {
		for b := int64(-height); b <= int64(height); b++ {
			for c := int64(-height); c <= int64(height); c++ {
				// Skip if c == 0 as per requirement
				if c == 0 {
					continue
				}

				// Calculate the roots of the quadratic
				roots, err := calculateRoots(a, b, c)
				if err != nil {
					continue // Skip complex roots
				}

				// Store the algebraic values
				for _, root := range roots {
					rootFloat, _ := root.Float64()
					values = append(values, rootFloat)
					count++
				}
			}
		}
	}

	// Sort the values to calculate gaps
	sort.Float64s(values)

	// Calculate gaps between adjacent values
	if len(values) >= 2 {
		smallest, median, largest, duplicateCount = calculateGaps(values)
	}

	return count, values, smallest, median, largest, duplicateCount
}

// processHeight calculates the gaps for both rational and quadratic algebraic numbers.
func processHeight(height int) HeightResult {

	// Process quadratic height
	quadraticCount, quadraticValues, quadraticSmallest, quadraticMedian, quadraticLargest, duplicateCount := processQuadraticHeight(height)

	// Calculate exponents for quadratic gaps
	quadraticSmallestExponent := calculateGapExponent(quadraticSmallest, height)

	// Create result
	result := HeightResult{
		Height:                     height,
		Count:                      quadraticCount,
		Values:                     quadraticValues,
		DuplicateCount:             duplicateCount,
		SmallestGap:                quadraticSmallest,
		MedianGap:                  quadraticMedian,
		LargestGap:                 quadraticLargest,
		SmallestGapExponent:        quadraticSmallestExponent,
	}

	return result
}


// createOutputFile creates a file for storing results.
func createOutputFile(path string, maxHeight int) (*os.File, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}

	// Write header to file
	timestamp := time.Now().Format(time.RFC3339)

	fmt.Fprintf(f, "# Algebraic number gap calculation (rational and quadratic)\n")
	fmt.Fprintf(f, "# Timestamp: %s\n", timestamp)
	fmt.Fprintf(f, "# Max height: %d\n", maxHeight)
	fmt.Fprintf(f, "# Height,DegreeType,Count,DuplicateCount,SmallestGap,MedianGap,LargestGap,SmallestGapExponent\n")

	return f, nil
}

func main() {
	// Parse command line arguments
	maxHeight := flag.Int("height", defaultHeight, "Maximum height to calculate")
	outputFile := flag.String("output", "", "Output file for results (default is stdout only)")
	flag.Parse()

	// Validate input
	if *maxHeight < 1 {
		fmt.Println("Height must be at least 1")
		os.Exit(1)
	}

	// Setup output file if specified
	var f *os.File
	if *outputFile != "" {
		var err error
		f, err = createOutputFile(*outputFile, *maxHeight)
		if err != nil {
			fmt.Printf("Error creating output file: %v\n", err)
			os.Exit(1)
		}
		defer f.Close()
	}

	fmt.Printf("Calculating gaps for height %d\n", *maxHeight)
	startTime := time.Now()

	result := processHeight(*maxHeight)

	// Display results and write to file
	// Display results for quadratic algebraic numbers
	fmt.Printf("Height %d (Quadratic): Count = %d, Duplicates = %d\n", result.Height, result.Count, result.DuplicateCount)
	fmt.Printf("  Gaps: Smallest = %e (T = %.4f), Median = %e, Largest = %e\n",
		result.SmallestGap, result.SmallestGapExponent, 
		result.MedianGap, 
		result.LargestGap)

	// Write to file if specified
	if f != nil {
		// Quadratic results
		fmt.Fprintf(f, "%d,quadratic,%d,%d,%.15f,%.15f,%.15f,%.15f\n",
			result.Height, result.Count, result.DuplicateCount,
			result.SmallestGap, result.MedianGap, result.LargestGap,
			result.SmallestGapExponent)

	}

	elapsedTime := time.Since(startTime)
	fmt.Printf("\nTotal calculation time: %s\n", elapsedTime)
}