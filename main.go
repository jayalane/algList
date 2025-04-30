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

// Error types for root calculations
var (
	// ErrComplexRoots is returned when the quadratic has complex roots.
	ErrComplexRoots = errors.New("complex roots not included in calculation")
	// ErrNonMinimalPoly is returned when the polynomial coefficients have a common factor
	ErrNonMinimalPoly = errors.New("non-minimal polynomial (coefficients have common factor)")
)

// PolynomialCoefficients stores the coefficients of a polynomial.
type PolynomialCoefficients struct {
	A int64 // Coefficient of x^2
	B int64 // Coefficient of x
	C int64 // Constant term
}

// AlgebraicValue stores a root value along with its polynomial coefficients.
type AlgebraicValue struct {
	Value        *big.Float
	Coefficients PolynomialCoefficients
}

// Gap stores information about a gap between two adjacent algebraic values.
type Gap struct {
	GapValue    *big.Float
	LeftValue   *AlgebraicValue
	RightValue  *AlgebraicValue
	GapExponent float64 // T where GapValue = H^(-T)
}

// HeightResult stores the calculation result for a specific height.
type HeightResult struct {
	Height                     int
	Count                      int
	Values                     []*AlgebraicValue // List of all algebraic values (roots) with full precision
	DuplicateCount             int               // Count of duplicate roots (gap == 0)
	SmallestGap                Gap               // Smallest gap between adjacent algebraic numbers
	MedianGap                  Gap               // Median gap between adjacent algebraic numbers
	LargestGap                 Gap               // Largest gap between adjacent algebraic numbers
	SignificantGaps            []Gap             // List of all gaps with T > 3
	DegreeType                 string            // "rational" or "quadratic"
	RationalCount              int               // Count for rational numbers
	RationalValues             []*AlgebraicValue // List of all rational values
	RationalSmallestGap        Gap               // Smallest gap between adjacent rational numbers
	RationalMedianGap          Gap               // Median gap between adjacent rational numbers
	RationalLargestGap         Gap               // Largest gap between adjacent rational numbers
	RationalSignificantGaps    []Gap             // List of all rational gaps with T > 3
}

// calculateRationalRoot computes the root of a linear equation px + q = 0.
func calculateRationalRoot(p, q int64) (*AlgebraicValue, error) {
	// Check if the polynomial is minimal (gcd(p, q) = 1)
	if !isMinimalPolynomial(0, p, q) {
		return nil, ErrNonMinimalPoly
	}

	// For px + q = 0, the root is -q/p
	// Convert inputs to big.Float for 128-bit precision
	pf := new(big.Float).SetPrec(precision).SetInt64(p)
	qf := new(big.Float).SetPrec(precision).SetInt64(q)

	// Calculate -q
	negQ := new(big.Float).Neg(qf)

	// Calculate -q/p
	root := new(big.Float).Quo(negQ, pf)

	// Create and return AlgebraicValue with coefficients
	return &AlgebraicValue{
		Value: root,
		Coefficients: PolynomialCoefficients{
			A: 0,    // Linear equation (no x^2 term)
			B: p,    // Coefficient of x
			C: q,    // Constant term
		},
	}, nil
}

// calculateRoots computes the roots of a quadratic equation ax^2 + bx + c = 0.
func calculateRoots(a, b, c int64) ([]*AlgebraicValue, error) {
	// Check if the polynomial is minimal (gcd(a, b, c) = 1)
	if !isMinimalPolynomial(a, b, c) {
		return nil, ErrNonMinimalPoly
	}
	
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
	root1Value := new(big.Float).Add(negB, sqrtDisc)
	root1Value.Quo(root1Value, twoA)

	// Second root: (-b - sqrt(b^2 - 4ac)) / (2a)
	root2Value := new(big.Float).Sub(negB, sqrtDisc)
	root2Value.Quo(root2Value, twoA)

	// Create algebraic values with coefficients
	root1 := &AlgebraicValue{
		Value: root1Value,
		Coefficients: PolynomialCoefficients{
			A: a,
			B: b,
			C: c,
		},
	}

	root2 := &AlgebraicValue{
		Value: root2Value,
		Coefficients: PolynomialCoefficients{
			A: a,
			B: b,
			C: c,
		},
	}

	return []*AlgebraicValue{root1, root2}, nil
}

// calculateGapExponent calculates T where gap = height^(-T)
func calculateGapExponent(gap *big.Float, height int) float64 {
	// If gap is 0, return infinity as exponent
	if gap.Sign() == 0 {
		return math.Inf(1)
	}
	
	// Convert big.Float to float64 for logarithm calculation
	gapFloat64, _ := gap.Float64()
	
	// Special case for height 1, where H^(-T) = 1^(-T) = 1 for any T
	// Instead, just return the negative log2 of the gap
	if height == 1 {
		return -math.Log2(gapFloat64)
	}
	
	// T = -log_H(gap) = -ln(gap)/ln(H)
	return -math.Log(gapFloat64) / math.Log(float64(height))
}

// calculateGaps calculates the smallest, median, and largest gaps between sorted values,
// and counts duplicate values (gaps of zero)
// Also returns a slice of all significant gaps (T > 3)
func calculateGaps(values []*AlgebraicValue, height int) (smallestGap, medianGap, largestGap Gap, significantGaps []Gap, duplicateCount int) {
	if len(values) < 2 {
		zeroFloat := new(big.Float).SetPrec(precision).SetInt64(0)
		emptyGap := Gap{
			GapValue:    zeroFloat,
			LeftValue:   nil,
			RightValue:  nil,
			GapExponent: 0,
		}
		return emptyGap, emptyGap, emptyGap, nil, 0
	}

	// Calculate gaps between adjacent values
	type gapWithInfo struct {
		gapValue    *big.Float
		leftIndex   int
		rightIndex  int
		gapExponent float64
	}

	gapsWithInfo := make([]gapWithInfo, len(values)-1)
	significantGaps = make([]Gap, 0, 10) // Pre-allocate space for significant gaps
	
	for i := 0; i < len(values)-1; i++ {
		gapValue := new(big.Float).SetPrec(precision)
		gapValue.Sub(values[i+1].Value, values[i].Value)
		
		// Calculate the gap exponent
		exponent := calculateGapExponent(gapValue, height)
		
		gapsWithInfo[i] = gapWithInfo{
			gapValue:    gapValue,
			leftIndex:   i,
			rightIndex:  i + 1,
			gapExponent: exponent,
		}
		
		// Check if this is a significant gap (T > 3)
		if exponent > 3 && gapValue.Sign() != 0 {
			significantGap := Gap{
				GapValue:    new(big.Float).Copy(gapValue),
				LeftValue:   values[i],
				RightValue:  values[i+1],
				GapExponent: exponent,
			}
			significantGaps = append(significantGaps, significantGap)
		}
		
		// Count duplicates (gap == 0)
		if gapValue.Sign() == 0 {
			duplicateCount++
		}
	}

	// Sort the gaps by value
	sort.Slice(gapsWithInfo, func(i, j int) bool {
		return gapsWithInfo[i].gapValue.Cmp(gapsWithInfo[j].gapValue) < 0
	})

	// Find smallest non-zero gap
	var smallestGapWithInfo *gapWithInfo
	for i := 0; i < len(gapsWithInfo); i++ {
		if gapsWithInfo[i].gapValue.Sign() != 0 {
			smallestGapWithInfo = &gapsWithInfo[i]
			break
		}
	}
	
	// If all gaps are zero, set smallest to zero
	if smallestGapWithInfo == nil {
		zeroFloat := new(big.Float).SetPrec(precision).SetInt64(0)
		smallestGap = Gap{
			GapValue:    zeroFloat,
			LeftValue:   nil,
			RightValue:  nil,
			GapExponent: 0,
		}
	} else {
		smallestGap = Gap{
			GapValue:    smallestGapWithInfo.gapValue,
			LeftValue:   values[smallestGapWithInfo.leftIndex],
			RightValue:  values[smallestGapWithInfo.rightIndex],
			GapExponent: smallestGapWithInfo.gapExponent,
		}
	}
	
	// Set largest gap
	largestGapWithInfo := &gapsWithInfo[len(gapsWithInfo)-1]
	largestGap = Gap{
		GapValue:    largestGapWithInfo.gapValue,
		LeftValue:   values[largestGapWithInfo.leftIndex],
		RightValue:  values[largestGapWithInfo.rightIndex],
		GapExponent: largestGapWithInfo.gapExponent,
	}

	// Calculate median gap
	var medianGapWithInfo *gapWithInfo
	if len(gapsWithInfo)%2 == 0 {
		// Even number of gaps - we'll just use the higher of the two middle values
		medianGapWithInfo = &gapsWithInfo[len(gapsWithInfo)/2]
	} else {
		// Odd number of gaps
		medianGapWithInfo = &gapsWithInfo[len(gapsWithInfo)/2]
	}
	
	medianGap = Gap{
		GapValue:    medianGapWithInfo.gapValue,
		LeftValue:   values[medianGapWithInfo.leftIndex],
		RightValue:  values[medianGapWithInfo.rightIndex],
		GapExponent: medianGapWithInfo.gapExponent,
	}

	// Sort significant gaps by their exponent (T value) in descending order
	if len(significantGaps) > 0 {
		sort.Slice(significantGaps, func(i, j int) bool {
			return significantGaps[i].GapExponent > significantGaps[j].GapExponent
		})
	}

	return smallestGap, medianGap, largestGap, significantGaps, duplicateCount
}

// processRationalHeight calculates the gaps for rational numbers at a specific height.
func processRationalHeight(height int) (count int, values []*AlgebraicValue, smallestGap, medianGap, largestGap Gap, significantGaps []Gap, duplicateCount int) {
	// Pre-allocate the slice with an estimated capacity
	// Rough estimate: for height h, we have about h*(2h+1) linear equations with rational roots
	estimatedCapacity := 2 * height * height
	values = make([]*AlgebraicValue, 0, estimatedCapacity)

	// Count for skipped non-minimal polynomials
	skippedCount := 0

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
			root, err := calculateRationalRoot(p, q)
			if err == ErrNonMinimalPoly {
				skippedCount++
				continue
			}

			// Store the actual rational value with full precision
			values = append(values, root)
			count++
		}
	}

	// Sort the values to calculate gaps
	sort.Slice(values, func(i, j int) bool {
		return values[i].Value.Cmp(values[j].Value) < 0
	})

	// Calculate gaps between adjacent values
	if len(values) >= 2 {
		smallestGap, medianGap, largestGap, significantGaps, duplicateCount = calculateGaps(values, height)
	} else {
		// Initialize with zeros if no values
		zeroFloat := new(big.Float).SetPrec(precision).SetInt64(0)
		emptyGap := Gap{
			GapValue:    zeroFloat,
			LeftValue:   nil,
			RightValue:  nil,
			GapExponent: 0,
		}
		smallestGap = emptyGap
		medianGap = emptyGap
		largestGap = emptyGap
		significantGaps = nil
	}

	// Print information about skipped non-minimal polynomials
	if skippedCount > 0 {
		fmt.Printf("Skipped %d non-minimal linear polynomials\n", skippedCount)
	}

	return count, values, smallestGap, medianGap, largestGap, significantGaps, duplicateCount
}

// processQuadraticHeight calculates the gaps for quadratic algebraic numbers at a specific height.
func processQuadraticHeight(height int) (count int, values []*AlgebraicValue, smallestGap, medianGap, largestGap Gap, significantGaps []Gap, duplicateCount int) {
	// Pre-allocate the slice with an estimated capacity
	// Rough estimate: for height h, we have about h*(2h+1)*(2h) quadratics with real roots
	// Each quadratic has 2 roots, so roughly 4*h^3 distances
	estimatedCapacity := 4 * height * height * height
	values = make([]*AlgebraicValue, 0, estimatedCapacity)

	// Track statistics
	complexRootsCount := 0
	skippedCount := 0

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
				if err == ErrComplexRoots {
					complexRootsCount++
					continue
				} else if err == ErrNonMinimalPoly {
					skippedCount++
					continue
				}

				// Store the algebraic values with full precision
				for _, root := range roots {
					values = append(values, root)
					count++
				}
			}
		}
	}

	// Sort the values to calculate gaps
	sort.Slice(values, func(i, j int) bool {
		return values[i].Value.Cmp(values[j].Value) < 0
	})

	// Calculate gaps between adjacent values
	if len(values) >= 2 {
		smallestGap, medianGap, largestGap, significantGaps, duplicateCount = calculateGaps(values, height)
	} else {
		// Initialize with zeros if no values
		zeroFloat := new(big.Float).SetPrec(precision).SetInt64(0)
		emptyGap := Gap{
			GapValue:    zeroFloat,
			LeftValue:   nil,
			RightValue:  nil,
			GapExponent: 0,
		}
		smallestGap = emptyGap
		medianGap = emptyGap
		largestGap = emptyGap
		significantGaps = nil
	}

	// Print information about skipped non-minimal polynomials and complex roots
	if skippedCount > 0 {
		fmt.Printf("Skipped %d non-minimal quadratic polynomials\n", skippedCount)
	}
	if complexRootsCount > 0 {
		fmt.Printf("Skipped %d quadratics with complex roots\n", complexRootsCount)
	}

	return count, values, smallestGap, medianGap, largestGap, significantGaps, duplicateCount
}

// processHeight calculates the gaps for both rational and quadratic algebraic numbers.
func processHeight(height int) HeightResult {

	// Process quadratic height
	quadraticCount, quadraticValues, quadraticSmallestGap, quadraticMedianGap, quadraticLargestGap, significantGaps, duplicateCount := processQuadraticHeight(height)

	// Create result
	result := HeightResult{
		Height:              height,
		Count:               quadraticCount,
		Values:              quadraticValues,
		DuplicateCount:      duplicateCount,
		SmallestGap:         quadraticSmallestGap,
		MedianGap:           quadraticMedianGap,
		LargestGap:          quadraticLargestGap,
		SignificantGaps:     significantGaps,
		DegreeType:          "quadratic",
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
	fmt.Fprintf(f, "# For gaps with T > 3, polynomial coefficients are tracked and displayed\n")
	fmt.Fprintf(f, "# Non-minimal polynomials (gcd(a,b,c) > 1) are skipped to avoid duplicate roots\n")

	return f, nil
}

// gcd calculates the greatest common divisor of two integers
func gcd(a, b int64) int64 {
	a, b = abs(a), abs(b)
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// gcd3 calculates the greatest common divisor of three integers
func gcd3(a, b, c int64) int64 {
	return gcd(gcd(a, b), c)
}

// abs returns the absolute value of an integer
func abs(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}

// isMinimalPolynomial checks if a polynomial is in minimal form (gcd of coefficients is 1)
func isMinimalPolynomial(a, b, c int64) bool {
	// For linear polynomials (a = 0), check if gcd(b, c) = 1
	if a == 0 {
		return gcd(b, c) == 1
	}
	
	// For quadratic polynomials, check if gcd(a, b, c) = 1
	return gcd3(a, b, c) == 1
}

// formatPolynomial formats polynomial coefficients as a string
func formatPolynomial(coef PolynomialCoefficients) string {
	if coef.A == 0 {
		// Linear polynomial: Bx + C
		return fmt.Sprintf("%dx + %d", coef.B, coef.C)
	} else {
		// Quadratic polynomial: Ax^2 + Bx + C
		return fmt.Sprintf("%dx^2 + %dx + %d", coef.A, coef.B, coef.C)
	}
}

// displaySignificantGap shows detailed information about a gap with T > 3
func displaySignificantGap(gap Gap) {
	if gap.GapExponent <= 3 || gap.LeftValue == nil || gap.RightValue == nil {
		return
	}
	
	gapValue, _ := gap.GapValue.Float64()
	leftValue, _ := gap.LeftValue.Value.Float64()
	rightValue, _ := gap.RightValue.Value.Float64()
	
	fmt.Printf("\nSignificant gap found with T = %.4f:\n", gap.GapExponent)
	fmt.Printf("  Gap value: %e\n", gapValue)
	fmt.Printf("  Left value: %e\n", leftValue)
	fmt.Printf("    Polynomial: %s\n", formatPolynomial(gap.LeftValue.Coefficients))
	fmt.Printf("  Right value: %e\n", rightValue)
	fmt.Printf("    Polynomial: %s\n", formatPolynomial(gap.RightValue.Coefficients))
}

// displayAllSignificantGaps shows all gaps with T > 3
func displayAllSignificantGaps(gaps []Gap) {
	if len(gaps) == 0 {
		fmt.Println("\nNo significant gaps found (T > 3)")
		return
	}
	
	fmt.Printf("\nFound %d significant gaps (T > 3):\n", len(gaps))
	for i, gap := range gaps {
		fmt.Printf("\n[%d] ", i+1)
		displaySignificantGap(gap)
	}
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
	
	// Convert big.Float values to float64 for display
	smallestFloat, _ := result.SmallestGap.GapValue.Float64()
	medianFloat, _ := result.MedianGap.GapValue.Float64()
	largestFloat, _ := result.LargestGap.GapValue.Float64()
	
	fmt.Printf("  Gaps: Smallest = %e (T = %.4f), Median = %e, Largest = %e\n",
		smallestFloat, result.SmallestGap.GapExponent, 
		medianFloat, 
		largestFloat)
	
	// Display information about all significant gaps (T > 3)
	displayAllSignificantGaps(result.SignificantGaps)
	
	// Write to file if specified
	if f != nil {
		// Convert big.Float values to float64 for file output
		smallestFloat, _ := result.SmallestGap.GapValue.Float64()
		medianFloat, _ := result.MedianGap.GapValue.Float64()
		largestFloat, _ := result.LargestGap.GapValue.Float64()
		
		// Quadratic results
		fmt.Fprintf(f, "%d,quadratic,%d,%d,%.15e,%.15e,%.15e,%.15f\n",
			result.Height, result.Count, result.DuplicateCount,
			smallestFloat, medianFloat, largestFloat,
			result.SmallestGap.GapExponent)
		
		// Add all significant gap details to the file
		if len(result.SignificantGaps) > 0 {
			fmt.Fprintf(f, "# Found %d significant gaps (T > 3)\n", len(result.SignificantGaps))
			
			for i, gap := range result.SignificantGaps {
				gapValue, _ := gap.GapValue.Float64()
				leftValue, _ := gap.LeftValue.Value.Float64()
				rightValue, _ := gap.RightValue.Value.Float64()
				
				fmt.Fprintf(f, "# [%d] Significant gap with T = %.4f, Gap = %.15e\n", i+1, gap.GapExponent, gapValue)
				fmt.Fprintf(f, "#     Left value: %.15e, Polynomial: %s\n", 
					leftValue, formatPolynomial(gap.LeftValue.Coefficients))
				fmt.Fprintf(f, "#     Right value: %.15e, Polynomial: %s\n", 
					rightValue, formatPolynomial(gap.RightValue.Coefficients))
			}
		} else {
			fmt.Fprintf(f, "# No significant gaps found (T > 3)\n")
		}
	}

	elapsedTime := time.Since(startTime)
	fmt.Printf("\nTotal calculation time: %s\n", elapsedTime)
}