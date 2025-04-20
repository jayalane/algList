package main

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"math/big"
	"os"
	"runtime"
	"sort"
	"sync"
	"time"
)

// Precision for big.Float operations.
const precision = 128

// Constants to avoid magic numbers.
const (
	four          = 4
	two           = 2
	defaultHeight = 10
	defaultWorkers = 0 // 0 means use number of available CPUs
)

// ErrComplexRoots is returned when the quadratic has complex roots.
var ErrComplexRoots = errors.New("complex roots not included in calculation")

// HeightResult stores the calculation result for a specific height.
type HeightResult struct {
	Height  int
	Sum     *big.Float
	Count   int
	Average float64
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

// distanceToNearestInteger calculates ||x|| - the distance to the nearest integer.
func distanceToNearestInteger(x *big.Float) *big.Float {
	// Convert to float64 temporarily to get integer and fractional parts
	xFloat64, _ := x.Float64()

	// Get the nearest integer
	nearest := math.Round(xFloat64)

	// Create big.Float versions with high precision
	xBig := new(big.Float).SetPrec(precision).Set(x)
	nearestBig := new(big.Float).SetPrec(precision).SetFloat64(nearest)

	// Calculate the absolute difference
	diff := new(big.Float).SetPrec(precision)
	diff.Sub(xBig, nearestBig)
	diff.Abs(diff)

	return diff
}

// processHeight calculates the sum of distances for a specific height.
func processHeight(height int) HeightResult {
	sum := new(big.Float).SetPrec(precision).SetInt64(0)
	count := 0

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

				// Calculate distance to nearest integer for each root
				for _, root := range roots {
					dist := distanceToNearestInteger(root)
					sum.Add(sum, dist)
					count++
				}
			}
		}
	}

	// Calculate average
	sumFloat, _ := sum.Float64()
	average := 0.0
	if count > 0 {
		average = sumFloat / float64(count)
	}

	return HeightResult{
		Height:  height,
		Sum:     sum,
		Count:   count,
		Average: average,
	}
}

// worker processes heights from the jobs channel and sends results to the results channel.
func worker(jobs <-chan int, results chan<- HeightResult, wg *sync.WaitGroup) {
	defer wg.Done()
	for height := range jobs {
		result := processHeight(height)
		results <- result
	}
}

// createOutputFile creates a file for storing results.
func createOutputFile(path string, maxHeight int) (*os.File, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}

	// Write header to file
	timestamp := time.Now().Format(time.RFC3339)

	fmt.Fprintf(f, "# Algebraic quadratics distance sum calculation\n")
	fmt.Fprintf(f, "# Timestamp: %s\n", timestamp)
	fmt.Fprintf(f, "# Max height: %d\n", maxHeight)
	fmt.Fprintf(f, "# Height,Sum,Count,Average\n")

	return f, nil
}

func main() {
	// Parse command line arguments
	maxHeight := flag.Int("height", defaultHeight, "Maximum height to calculate")
	outputFile := flag.String("output", "", "Output file for results (default is stdout only)")
	numWorkers := flag.Int("workers", defaultWorkers, "Number of worker goroutines (default: number of CPU cores)")
	flag.Parse()

	// Validate input
	if *maxHeight < 1 {
		fmt.Println("Height must be at least 1")
		os.Exit(1)
	}

	// Determine number of workers
	workers := *numWorkers
	if workers <= 0 {
		workers = runtime.NumCPU()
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

	fmt.Printf("Calculating sums for heights 1 to %d using %d workers\n", *maxHeight, workers)
	startTime := time.Now()

	// Create job and result channels
	jobs := make(chan int, *maxHeight)
	results := make(chan HeightResult, *maxHeight)

	// Start worker pool
	var wg sync.WaitGroup
	for w := 1; w <= workers; w++ {
		wg.Add(1)
		go worker(jobs, results, &wg)
	}

	// Send jobs to worker pool
	go func() {
		for height := 1; height <= *maxHeight; height++ {
			jobs <- height
		}
		close(jobs)
	}()

	// Wait for all results to come in
	resultList := make([]HeightResult, 0, *maxHeight)
	for i := 0; i < *maxHeight; i++ {
		result := <-results
		resultList = append(resultList, result)
		
		// Display progress every 5 heights or for the first few
		if i < 5 || i%5 == 0 {
			fmt.Printf("Progress: %d/%d heights processed\n", i+1, *maxHeight)
		}
	}

	// Wait for all workers to finish
	go func() {
		wg.Wait()
		close(results)
	}()

	// Sort results by height for consistent output
	sort.Slice(resultList, func(i, j int) bool {
		return resultList[i].Height < resultList[j].Height
	})

	// Display results and write to file
	for _, result := range resultList {
		sumFloat, _ := result.Sum.Float64()

		// Display results
		fmt.Printf("Height %d: Sum = %.6f, Count = %d, Average = %.6f\n",
			result.Height, sumFloat, result.Count, result.Average)

		// Write to file if specified
		if f != nil {
			fmt.Fprintf(f, "%d,%.15f,%d,%.15f\n", result.Height, sumFloat, result.Count, result.Average)
		}
	}

	elapsedTime := time.Since(startTime)
	fmt.Printf("\nTotal calculation time: %s\n", elapsedTime)
}