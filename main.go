package main

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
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
	
	// Image generation constants
	imageWidth     = 800
	imageHeight    = 400
	padding        = 20
	axisThickness  = 2
	pointRadius    = 2
	plotLineWidth  = 1
	
	// Default output directory for CDF images
	defaultImgDir  = "cdf_images"
)

// Define colors (cannot be constants)
var (
	bgColor   = color.RGBA{255, 255, 255, 255} // White
	axisColor = color.RGBA{0, 0, 0, 255}       // Black
	plotColor = color.RGBA{0, 0, 255, 255}     // Blue
)

// ErrComplexRoots is returned when the quadratic has complex roots.
var ErrComplexRoots = errors.New("complex roots not included in calculation")

// HeightResult stores the calculation result for a specific height.
type HeightResult struct {
	Height     int
	Sum        *big.Float
	Count      int
	Average    float64
	Distances  []float64 // List of all distances for CDF generation
	ImgPath    string    // Path to the generated CDF image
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
func processHeight(height int, imgDir string, generateCDF bool) HeightResult {
	sum := new(big.Float).SetPrec(precision).SetInt64(0)
	count := 0
	
	// Store all distances for CDF generation
	var distances []float64
	if generateCDF {
		// Pre-allocate the slice with an estimated capacity
		// Rough estimate: for height h, we have about h*(2h+1)*(2h) quadratics with real roots
		// Each quadratic has 2 roots, so roughly 4*h^3 distances
		estimatedCapacity := 4 * height * height * height
		distances = make([]float64, 0, estimatedCapacity)
	}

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
					
					if generateCDF {
						// Store distance for CDF
						distFloat, _ := dist.Float64()
						distances = append(distances, distFloat)
					}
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
	
	result := HeightResult{
		Height:     height,
		Sum:        sum,
		Count:      count,
		Average:    average,
		Distances:  distances,
	}
	
	// Generate CDF image if requested
	if generateCDF && len(distances) > 0 {
		imgPath, err := generateCDFImage(height, distances, imgDir)
		if err != nil {
			fmt.Printf("Warning: failed to generate CDF image for height %d: %v\n", height, err)
		} else {
			result.ImgPath = imgPath
		}
	}

	return result
}

// worker processes heights from the jobs channel and sends results to the results channel.
func worker(jobs <-chan int, results chan<- HeightResult, wg *sync.WaitGroup, imgDir string, generateCDF bool) {
	defer wg.Done()
	for height := range jobs {
		result := processHeight(height, imgDir, generateCDF)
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
	fmt.Fprintf(f, "# Height,Sum,Count,Average,CDFImagePath\n")

	return f, nil
}

// generateCDFImage creates a PNG image showing the CDF of the distances.
// Returns the path to the generated image.
func generateCDFImage(height int, distances []float64, outputDir string) (string, error) {
	// Create output directory if it doesn't exist
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create output directory: %w", err)
	}

	// Sort distances for CDF
	sort.Float64s(distances)

	// Create a new RGBA image
	img := image.NewRGBA(image.Rect(0, 0, imageWidth, imageHeight))
	
	// Fill the image with background color
	draw.Draw(img, img.Bounds(), &image.Uniform{bgColor}, image.Point{}, draw.Src)

	// Get the maximum distance (should be less than or equal to 0.5)
	maxDistance := 0.5
	
	// Draw axes
	drawAxes(img, maxDistance)
	
	// Draw CDF
	drawCDF(img, distances, maxDistance)
	
	// Create the output file
	imgPath := filepath.Join(outputDir, fmt.Sprintf("cdf_height_%d.png", height))
	outFile, err := os.Create(imgPath)
	if err != nil {
		return "", fmt.Errorf("failed to create image file: %w", err)
	}
	defer outFile.Close()

	// Write the image
	if err := png.Encode(outFile, img); err != nil {
		return "", fmt.Errorf("failed to encode PNG: %w", err)
	}

	return imgPath, nil
}

// drawAxes draws X and Y axes on the image
func drawAxes(img *image.RGBA, maxDistance float64) {
	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	
	// Draw X-axis (horizontal)
	for x := padding; x < width-padding; x++ {
		for y := height - padding - axisThickness/2; y < height-padding+axisThickness/2; y++ {
			img.Set(x, y, axisColor)
		}
	}
	
	// Draw Y-axis (vertical)
	for y := padding; y < height-padding; y++ {
		for x := padding - axisThickness/2; x < padding+axisThickness/2; x++ {
			img.Set(x, y, axisColor)
		}
	}
	
	// Draw tick marks and labels (omitted for simplicity)
}

// drawCDF draws the cumulative distribution function
func drawCDF(img *image.RGBA, distances []float64, maxDistance float64) {
	if len(distances) == 0 {
		return
	}
	
	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	
	// Calculate plot area dimensions
	plotWidth := width - 2*padding
	plotHeight := height - 2*padding
	
	// Start at (0,0) in plot coordinates
	lastX := padding
	lastY := height - padding
	
	// Draw CDF line
	for i, y := range linspace(0, 1, 1000) {
		// Find the corresponding x value in the CDF
		idx := int(float64(len(distances)) * y)
		if idx >= len(distances) {
			idx = len(distances) - 1
		}
		
		x := padding + int(float64(plotWidth)*(distances[idx]/maxDistance))
		y := height - padding - int(float64(plotHeight)*y)
		
		// Draw line from last point to current point
		if i > 0 {
			drawLine(img, lastX, lastY, x, y, plotColor)
		}
		
		lastX = x
		lastY = y
	}
}

// linspace generates num evenly spaced points from start to end
func linspace(start, end float64, num int) []float64 {
	result := make([]float64, num)
	step := (end - start) / float64(num-1)
	
	for i := 0; i < num; i++ {
		result[i] = start + float64(i)*step
	}
	
	return result
}

// drawLine draws a line from (x1,y1) to (x2,y2)
func drawLine(img *image.RGBA, x1, y1, x2, y2 int, c color.RGBA) {
	dx := abs(x2 - x1)
	dy := abs(y2 - y1)
	
	var sx, sy int
	if x1 < x2 {
		sx = 1
	} else {
		sx = -1
	}
	
	if y1 < y2 {
		sy = 1
	} else {
		sy = -1
	}
	
	err := dx - dy
	
	for {
		img.Set(x1, y1, c)
		
		if x1 == x2 && y1 == y2 {
			break
		}
		
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x1 += sx
		}
		
		if e2 < dx {
			err += dx
			y1 += sy
		}
	}
}

// abs returns the absolute value of x
func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func main() {
	// Parse command line arguments
	maxHeight := flag.Int("height", defaultHeight, "Maximum height to calculate")
	outputFile := flag.String("output", "", "Output file for results (default is stdout only)")
	numWorkers := flag.Int("workers", defaultWorkers, "Number of worker goroutines (default: number of CPU cores)")
	imgDir := flag.String("imgdir", defaultImgDir, "Directory for CDF images")
	skipCDF := flag.Bool("skip-cdf", false, "Skip CDF image generation")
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

	// Create image directory if generating CDFs
	if !*skipCDF {
		if err := os.MkdirAll(*imgDir, 0755); err != nil {
			fmt.Printf("Warning: could not create image directory %s: %v\n", *imgDir, err)
			*skipCDF = true
		}
	}

	fmt.Printf("Calculating sums for heights 1 to %d using %d workers\n", *maxHeight, workers)
	if !*skipCDF {
		fmt.Printf("CDF images will be saved to %s\n", *imgDir)
	}
	startTime := time.Now()

	// Create job and result channels
	jobs := make(chan int, *maxHeight)
	results := make(chan HeightResult, *maxHeight)

	// Start worker pool
	var wg sync.WaitGroup
	for w := 1; w <= workers; w++ {
		wg.Add(1)
		go worker(jobs, results, &wg, *imgDir, !*skipCDF)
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
		fmt.Printf("Height %d: Sum = %.6f, Count = %d, Average = %.6f", 
			result.Height, sumFloat, result.Count, result.Average)
		
		if !*skipCDF && result.ImgPath != "" {
			fmt.Printf(", CDF: %s", result.ImgPath)
		}
		fmt.Println()

		// Write to file if specified
		if f != nil {
			imgPath := result.ImgPath
			if imgPath == "" {
				imgPath = "N/A"
			}
			fmt.Fprintf(f, "%d,%.15f,%d,%.15f,%s\n", 
				result.Height, sumFloat, result.Count, result.Average, imgPath)
		}
	}

	elapsedTime := time.Since(startTime)
	fmt.Printf("\nTotal calculation time: %s\n", elapsedTime)
}