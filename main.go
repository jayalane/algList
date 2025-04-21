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
	padding        = 50
	axisThickness  = 2
	pointRadius    = 2
	plotLineWidth  = 2

	// Default output directory for CDF images
	defaultImgDir = "cdf_images"
)

// Define colors (cannot be constants)
var (
	bgColor    = color.RGBA{255, 255, 255, 255} // White
	axisColor  = color.RGBA{0, 0, 0, 255}       // Black
	plotColor  = color.RGBA{0, 0, 255, 255}     // Blue
	plot2Color = color.RGBA{255, 0, 0, 255}     // Red
	gridColor  = color.RGBA{200, 200, 200, 255} // Light Gray
)

// ErrComplexRoots is returned when the quadratic has complex roots.
var ErrComplexRoots = errors.New("complex roots not included in calculation")

// HeightResult stores the calculation result for a specific height.
type HeightResult struct {
	Height    int
	Sum       *big.Float
	Count     int
	Average   float64
	Distances []float64 // List of all distances for CDF generation
	ImgPath   string    // Path to the generated CDF image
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
		Height:    height,
		Sum:       sum,
		Count:     count,
		Average:   average,
		Distances: distances,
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

// drawLine draws a line on an image
func drawLine(img *image.RGBA, x0, y0, x1, y1 int, col color.RGBA) {
	dx := abs(x1 - x0)
	dy := abs(y1 - y0)
	
	var sx, sy int
	if x0 < x1 {
		sx = 1
	} else {
		sx = -1
	}
	
	if y0 < y1 {
		sy = 1
	} else {
		sy = -1
	}
	
	err := dx - dy
	
	for {
		img.Set(x0, y0, col)
		
		if x0 == x1 && y0 == y1 {
			break
		}
		
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		
		if e2 < dx {
			err += dx
			y0 += sy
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

// mapToScreen converts a data point to screen coordinates
func mapToScreen(x, y, minX, maxX, minY, maxY float64, plotX, plotY, plotWidth, plotHeight int) (int, int) {
	screenX := plotX + int((x-minX)/(maxX-minX)*float64(plotWidth))
	screenY := plotY + plotHeight - int((y-minY)/(maxY-minY)*float64(plotHeight))
	return screenX, screenY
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
	
	// Fill with white background
	draw.Draw(img, img.Bounds(), image.NewUniform(bgColor), image.Point{}, draw.Src)

	// Plot area
	plotX := padding
	plotY := padding
	plotWidth := imageWidth - 2*padding
	plotHeight := imageHeight - 2*padding

	// Draw title (at the top)
	title := fmt.Sprintf("Algebraic Quadratics - Height %d (Count: %d)", height, len(distances))
	drawText(img, title, imageWidth/2, padding/2, axisColor)

	// Draw distribution (histogram)
	numBins := 50
	bins := make([]int, numBins)
	maxBin := 0

	for _, dist := range distances {
		binIdx := int(dist / 0.5 * float64(numBins))
		if binIdx >= numBins {
			binIdx = numBins - 1
		}
		bins[binIdx]++
		if bins[binIdx] > maxBin {
			maxBin = bins[binIdx]
		}
	}

	// Draw axes
	drawLine(img, plotX, plotY+plotHeight, plotX+plotWidth, plotY+plotHeight, axisColor)  // X-axis
	drawLine(img, plotX, plotY, plotX, plotY+plotHeight, axisColor)  // Y-axis

	// X-axis label
	drawText(img, "Distance to Nearest Integer", plotX+plotWidth/2, plotY+plotHeight+30, axisColor)
	drawText(img, "0.0", plotX, plotY+plotHeight+15, axisColor)
	drawText(img, "0.5", plotX+plotWidth, plotY+plotHeight+15, axisColor)

	// Y-axis label
	drawText(img, "Cumulative Probability", plotX-35, plotY+plotHeight/2, axisColor)
	drawText(img, "0.0", plotX-20, plotY+plotHeight, axisColor)
	drawText(img, "1.0", plotX-20, plotY, axisColor)

	// Draw CDF line
	lastX, lastY := 0, 0
	for i := 0; i < len(distances); i++ {
		x, y := mapToScreen(
			distances[i], float64(i)/float64(len(distances)-1),
			0, 0.5, 0, 1,
			plotX, plotY, plotWidth, plotHeight,
		)
		
		if i > 0 {
			drawLine(img, lastX, lastY, x, y, plotColor)
		}
		
		lastX, lastY = x, y
	}

	// Draw average line
	var sum float64
	for _, d := range distances {
		sum += d
	}
	avgDist := sum / float64(len(distances))
	
	avgX, _ := mapToScreen(
		avgDist, 0,
		0, 0.5, 0, 1,
		plotX, plotY, plotWidth, plotHeight,
	)
	
	drawLine(img, avgX, plotY, avgX, plotY+plotHeight, plot2Color)
	drawText(img, fmt.Sprintf("Avg: %.6f", avgDist), avgX+5, plotY+20, plot2Color)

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

// drawText draws text on an image (simple implementation)
func drawText(img *image.RGBA, text string, x, y int, col color.RGBA) {
	// This is a simple implementation that just draws the basic
	// outline of the text using points. In a real application,
	// you would want to use a font rendering library.
	for i, char := range text {
		drawChar(img, char, x+i*7, y, col)
	}
}

// drawChar draws a single character (very basic implementation)
func drawChar(img *image.RGBA, char rune, x, y int, col color.RGBA) {
	// This is a very basic implementation that just draws a pixel
	// for each character. In a real application, you would want to
	// use a proper font rendering library.
	img.Set(x, y, col)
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