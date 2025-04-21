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
	imageWidth    = 800
	imageHeight   = 400
	padding       = 50
	axisThickness = 2
	pointRadius   = 2
	plotLineWidth = 2

	// Default output directory for PDF images
	defaultImgDir = "pdf_images"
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
	Height            int
	Sum               *big.Float
	Count             int
	Average           float64
	Distances         []float64  // List of all distances for PDF generation
	Values            []float64  // List of all algebraic values (roots)
	ImgPath           string     // Path to the generated PDF image
	DegreeType        string     // "rational" or "quadratic"
	RationalSum       *big.Float // Sum for rational numbers
	RationalCount     int        // Count for rational numbers
	RationalAverage   float64    // Average for rational numbers
	RationalDistances []float64  // List of all distances for rational PDF generation
	RationalValues    []float64  // List of all rational values
	RationalImgPath   string     // Path to the generated rational PDF image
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

// processRationalHeight calculates the sum of distances for rational numbers at a specific height.
func processRationalHeight(height int, imgDir string, generatePDF bool) (sum *big.Float, count int, distances, values []float64, imgPath string) {
	sum = new(big.Float).SetPrec(precision).SetInt64(0)
	count = 0

	// Store all distances and values for PDF generation
	if generatePDF {
		// Pre-allocate the slice with an estimated capacity
		// Rough estimate: for height h, we have about h*(2h+1) linear equations with rational roots
		estimatedCapacity := 2 * height * height
		distances = make([]float64, 0, estimatedCapacity)
		values = make([]float64, 0, estimatedCapacity)
	}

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

			// Calculate distance to nearest integer
			dist := distanceToNearestInteger(root)
			sum.Add(sum, dist)
			count++

			if generatePDF {
				// Store distance for PDF
				distFloat, _ := dist.Float64()
				distances = append(distances, distFloat)

				// Store the actual rational value
				rootFloat, _ := root.Float64()
				values = append(values, rootFloat)
			}
		}
	}

	// Generate PDF image if requested
	if generatePDF && len(distances) > 0 {
		var err error
		pdfDir := filepath.Join(imgDir, "rational")
		imgPath, err = generatePDFImage(height, distances, values, pdfDir, "RATIONAL")
		if err != nil {
			fmt.Printf("Warning: failed to generate rational PDF image for height %d: %v\n", height, err)
		}
	}

	return sum, count, distances, values, imgPath
}

// processQuadraticHeight calculates the sum of distances for quadratic algebraic numbers at a specific height.
func processQuadraticHeight(height int, imgDir string, generatePDF bool) (sum *big.Float, count int, distances, values []float64, imgPath string) {
	sum = new(big.Float).SetPrec(precision).SetInt64(0)
	count = 0

	// Store all distances and values for PDF generation
	if generatePDF {
		// Pre-allocate the slice with an estimated capacity
		// Rough estimate: for height h, we have about h*(2h+1)*(2h) quadratics with real roots
		// Each quadratic has 2 roots, so roughly 4*h^3 distances
		estimatedCapacity := 4 * height * height * height
		distances = make([]float64, 0, estimatedCapacity)
		values = make([]float64, 0, estimatedCapacity)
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

					if generatePDF {
						// Store distance for PDF
						distFloat, _ := dist.Float64()
						distances = append(distances, distFloat)

						// Store the actual algebraic value
						rootFloat, _ := root.Float64()
						values = append(values, rootFloat)
					}
				}
			}
		}
	}

	// Generate PDF image if requested
	if generatePDF && len(distances) > 0 {
		var err error
		pdfDir := filepath.Join(imgDir, "quadratic")
		imgPath, err = generatePDFImage(height, distances, values, pdfDir, "QUADRATIC")
		if err != nil {
			fmt.Printf("Warning: failed to generate quadratic PDF image for height %d: %v\n", height, err)
		}
	}

	return sum, count, distances, values, imgPath
}

// processHeight calculates the sum of distances for both rational and quadratic algebraic numbers.
func processHeight(height int, imgDir string, generatePDF bool) HeightResult {
	// Process rational height
	rationalSum, rationalCount, rationalDistances, rationalValues, rationalImgPath :=
		processRationalHeight(height, imgDir, generatePDF)

	// Process quadratic height
	quadraticSum, quadraticCount, quadraticDistances, quadraticValues, quadraticImgPath :=
		processQuadraticHeight(height, imgDir, generatePDF)

	// Calculate averages
	rationalSumFloat, _ := rationalSum.Float64()
	rationalAverage := 0.0
	if rationalCount > 0 {
		rationalAverage = rationalSumFloat / float64(rationalCount)
	}

	quadraticSumFloat, _ := quadraticSum.Float64()
	quadraticAverage := 0.0
	if quadraticCount > 0 {
		quadraticAverage = quadraticSumFloat / float64(quadraticCount)
	}

	// Create result
	result := HeightResult{
		Height:            height,
		Sum:               quadraticSum,       // Keep the main sum as quadratic for backward compatibility
		Count:             quadraticCount,     // Keep the main count as quadratic for backward compatibility
		Average:           quadraticAverage,   // Keep the main average as quadratic for backward compatibility
		Distances:         quadraticDistances, // Keep the main distances as quadratic for backward compatibility
		Values:            quadraticValues,    // Keep the main values as quadratic for backward compatibility
		ImgPath:           quadraticImgPath,   // Keep the main imgPath as quadratic for backward compatibility
		DegreeType:        "combined",
		RationalSum:       rationalSum,
		RationalCount:     rationalCount,
		RationalAverage:   rationalAverage,
		RationalDistances: rationalDistances,
		RationalValues:    rationalValues,
		RationalImgPath:   rationalImgPath,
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

// generatePDFImage creates a PNG image showing two probability density function plots:
// 1. The PDF of the algebraic values themselves
// 2. The PDF of the distances to nearest integers
// Returns the path to the generated image.
func generatePDFImage(height int, distances, values []float64, outputDir string, degreeType string) (string, error) {
	// Create output directory if it doesn't exist
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create output directory: %w", err)
	}

	// Sort distances and values for PDF
	sort.Float64s(distances)
	sort.Float64s(values)

	// Create a new RGBA image with double height to fit two plots
	img := image.NewRGBA(image.Rect(0, 0, imageWidth, imageHeight*2))

	// Fill with white background
	draw.Draw(img, img.Bounds(), image.NewUniform(bgColor), image.Point{}, draw.Src)

	// Use degree type in the title
	valuesTitle := fmt.Sprintf("%s VALUES", degreeType)
	distancesTitle := "DISTANCES TO NEAREST INTEGER"

	// Draw first plot (values PDF)
	drawPDFPlot(img, values, 0, valuesTitle, height)

	// Draw second plot (distances PDF)
	drawPDFPlot(img, distances, imageHeight, distancesTitle, height)

	// Create the output file
	imgPath := filepath.Join(outputDir, fmt.Sprintf("pdf_height_%d.png", height))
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

// drawPDFPlot draws a single PDF (Probability Density Function) plot at the specified yOffset
func drawPDFPlot(img *image.RGBA, data []float64, yOffset int, plotTitle string, height int) {
	// Plot area
	plotX := padding * 2
	plotY := yOffset + padding*2
	plotWidth := imageWidth - 4*padding
	plotHeight := imageHeight - 4*padding

	// Draw border around the entire plot
	drawLine(img, padding, yOffset+padding, imageWidth-padding, yOffset+padding, axisColor)
	drawLine(img, imageWidth-padding, yOffset+padding, imageWidth-padding, yOffset+imageHeight-padding, axisColor)
	drawLine(img, imageWidth-padding, yOffset+imageHeight-padding, padding, yOffset+imageHeight-padding, axisColor)
	drawLine(img, padding, yOffset+imageHeight-padding, padding, yOffset+padding, axisColor)

	// Draw title (at the top) - make it thicker and more visible
	titleY := yOffset + padding/2
	// Adjust title based on plot title (which now includes degree type)
	title := fmt.Sprintf("HEIGHT %d - %s", height, plotTitle)
	titleX := imageWidth / 2
	drawText(img, title, titleX, titleY, axisColor)

	// Calculate min and max values for x-axis scaling
	minValue, maxValue := data[0], data[len(data)-1]

	// When plotting distances, ensure max is at least 0.5 for consistency
	if plotTitle == "DISTANCES TO NEAREST INTEGER" && maxValue < 0.5 {
		maxValue = 0.5
	}

	// Round the min and max values for better tick labels
	minValue = math.Floor(minValue*10) / 10
	maxValue = math.Ceil(maxValue*10) / 10

	// Ensure we have some range
	if maxValue-minValue < 0.01 {
		maxValue = minValue + 1.0
	}

	// Draw count below the title
	countStr := fmt.Sprintf("COUNT: %d", len(data))
	drawText(img, countStr, titleX-150, titleY+20, axisColor)

	// Calculate average
	var sumForAvg float64
	for _, d := range data {
		sumForAvg += d
	}
	avgValue := sumForAvg / float64(len(data))

	avgStr := fmt.Sprintf("AVERAGE: %.6f", avgValue)
	drawText(img, avgStr, titleX+50, titleY+20, plot2Color)

	// Draw grid
	gridColor := color.RGBA{220, 220, 220, 255} // Light gray

	// Horizontal grid lines
	for i := 0; i <= 10; i++ {
		y := plotY + plotHeight - (plotHeight * i / 10)
		drawLine(img, plotX, y, plotX+plotWidth, y, gridColor)
	}

	// Vertical grid lines
	for i := 0; i <= 10; i++ {
		x := plotX + (plotWidth * i / 10)
		drawLine(img, x, plotY, x, plotY+plotHeight, gridColor)
	}

	// Draw axes (thicker than grid)
	drawLine(img, plotX, plotY+plotHeight, plotX+plotWidth, plotY+plotHeight, axisColor) // X-axis
	drawLine(img, plotX, plotY, plotX, plotY+plotHeight, axisColor)                      // Y-axis

	// X-axis label
	drawText(img, plotTitle, plotX+plotWidth/2, plotY+plotHeight+30, axisColor)

	// X-axis tick labels
	valueDelta := (maxValue - minValue) / 10.0
	for i := 0; i <= 10; i++ {
		x := plotX + (plotWidth * i / 10)
		tickValue := fmt.Sprintf("%.2f", minValue+valueDelta*float64(i))
		drawText(img, tickValue, x, plotY+plotHeight+15, axisColor)

		// Draw small tick marks
		drawLine(img, x, plotY+plotHeight, x, plotY+plotHeight+5, axisColor)
	}

	// Y-axis label
	// We draw it vertically by drawing each letter individually
	yAxisLabel := "PROBABILITY DENSITY"
	yLabelX := padding - 10
	yLabelStartY := plotY + plotHeight/2 - len(yAxisLabel)*4

	for i, char := range yAxisLabel {
		drawChar(img, char, yLabelX, yLabelStartY+i*10, axisColor, 1)
	}

	// Create PDF (histogram) from the data
	// Determine number of bins based on data size
	binCount := int(math.Sqrt(float64(len(data))))
	if binCount < 20 {
		binCount = 20 // Minimum number of bins
	}
	if binCount > 100 {
		binCount = 100 // Maximum number of bins
	}

	// Create bins
	bins := make([]int, binCount)
	binWidth := (maxValue - minValue) / float64(binCount)

	// Fill bins
	for _, value := range data {
		binIndex := int((value - minValue) / binWidth)
		if binIndex >= 0 && binIndex < binCount {
			bins[binIndex]++
		}
	}

	// Find maximum bin height for scaling
	maxBinHeight := 0
	for _, count := range bins {
		if count > maxBinHeight {
			maxBinHeight = count
		}
	}

	// Y-axis tick labels - for PDF, showing actual density values
	// Determine the max density value (normalized by bin width for proper PDF)
	maxDensity := 0.0
	if len(data) > 0 && binWidth > 0 {
		// For a proper PDF, normalize heights by total count and bin width
		maxDensity = float64(maxBinHeight) / (float64(len(data)) * binWidth)
	}

	if maxDensity == 0.0 {
		maxDensity = 1.0 // Fallback if calculation fails
	}

	// Now draw tick labels with actual density values
	for i := 0; i <= 10; i++ {
		y := plotY + plotHeight - (plotHeight * i / 10)
		// Scale from 0 to max density
		scaledValue := maxDensity * float64(i) / 10.0
		tickValue := fmt.Sprintf("%.3f", scaledValue)
		drawText(img, tickValue, plotX-40, y, axisColor)

		// Draw small tick marks
		drawLine(img, plotX-5, y, plotX, y, axisColor)
	}

	// Draw histogram bars - normalized for proper PDF
	barWidth := float64(plotWidth) / float64(binCount)
	for i, count := range bins {
		if count == 0 {
			continue
		}

		// Calculate normalized bar height (density)
		// For a proper PDF, each bar height should be:
		// (count / total) / binWidth, so the area under the curve sums to 1.0
		density := float64(count) / (float64(len(data)) * binWidth)

		// Scale to plot dimensions
		barHeight := (density / maxDensity) * float64(plotHeight)
		barX := plotX + int(float64(i)*barWidth)
		barY := plotY + plotHeight - int(barHeight)

		// Draw the bar
		for x := barX; x < barX+int(barWidth)-1; x++ {
			drawLine(img, x, plotY+plotHeight, x, barY, plotColor)
		}

		// Draw bar outline
		drawLine(img, barX, plotY+plotHeight, barX, barY, axisColor)
		drawLine(img, barX, barY, barX+int(barWidth)-1, barY, axisColor)
		drawLine(img, barX+int(barWidth)-1, barY, barX+int(barWidth)-1, plotY+plotHeight, axisColor)
	}

	// Draw a smooth curve through the tops of the bars (density estimate)
	// First, calculate the midpoints of each bar top using normalized density values
	points := make([][2]int, binCount)
	for i := range bins {
		// Calculate normalized density
		density := 0.0
		if len(data) > 0 && binWidth > 0 {
			density = float64(bins[i]) / (float64(len(data)) * binWidth)
		}

		// Scale to plot dimensions
		barHeight := 0.0
		if maxDensity > 0 {
			barHeight = (density / maxDensity) * float64(plotHeight)
		}

		x := plotX + int(float64(i)*barWidth+barWidth/2)
		y := plotY + plotHeight - int(barHeight)
		points[i] = [2]int{x, y}
	}

	// Draw a smoothed line connecting the points (simple approach)
	for i := 1; i < len(points); i++ {
		if bins[i-1] > 0 || bins[i] > 0 {
			drawLine(img, points[i-1][0], points[i-1][1], points[i][0], points[i][1], plot2Color)
		}
	}

	// Draw average line (vertical line at the average)
	avgX, _ := mapToScreen(
		avgValue, 0,
		minValue, maxValue, 0, 1,
		plotX, plotY, plotWidth, plotHeight,
	)

	// Draw dashed vertical line at the average
	for y := plotY; y < plotY+plotHeight; y += 5 {
		drawLine(img, avgX, y, avgX, y+3, plot2Color)
	}

	// Label the average line
	avgValueLabel := fmt.Sprintf("AVG = %.6f", avgValue)
	drawText(img, avgValueLabel, avgX-50, plotY+plotHeight-20, plot2Color)
}

// drawText draws text on an image (improved implementation with smaller font)
func drawText(img *image.RGBA, text string, x, y int, col color.RGBA) {
	// Draw a more legible text with smaller sizing
	scale := 1 // Smaller scale factor for text size
	xPos := x - len(text)*3*scale

	// We'll draw each letter by using a simple 5x7 pixel grid for each character
	for i, char := range text {
		drawChar(img, char, xPos+i*6*scale, y, col, scale)
	}
}

// drawChar draws a single character using a simple bitmap approach
func drawChar(img *image.RGBA, char rune, x, y int, col color.RGBA, scale int) {
	// Draw a more visible character using simple line patterns
	switch char {
	case 'A':
		drawLine(img, x, y+7*scale, x+2*scale, y, col)
		drawLine(img, x+2*scale, y, x+4*scale, y+7*scale, col)
		drawLine(img, x+scale, y+4*scale, x+3*scale, y+4*scale, col)
	case 'B', '8':
		drawLine(img, x, y, x, y+7*scale, col)
		drawLine(img, x, y, x+3*scale, y, col)
		drawLine(img, x+3*scale, y, x+3*scale, y+3*scale, col)
		drawLine(img, x+3*scale, y+3*scale, x, y+3*scale, col)
		drawLine(img, x, y+3*scale, x+3*scale, y+3*scale, col)
		drawLine(img, x+3*scale, y+3*scale, x+3*scale, y+7*scale, col)
		drawLine(img, x+3*scale, y+7*scale, x, y+7*scale, col)
	case 'C':
		drawLine(img, x+3*scale, y, x, y, col)
		drawLine(img, x, y, x, y+7*scale, col)
		drawLine(img, x, y+7*scale, x+3*scale, y+7*scale, col)
	case 'D':
		drawLine(img, x, y, x, y+7*scale, col)
		drawLine(img, x, y, x+2*scale, y, col)
		drawLine(img, x+2*scale, y, x+3*scale, y+1*scale, col)
		drawLine(img, x+3*scale, y+1*scale, x+3*scale, y+6*scale, col)
		drawLine(img, x+3*scale, y+6*scale, x+2*scale, y+7*scale, col)
		drawLine(img, x+2*scale, y+7*scale, x, y+7*scale, col)
	case 'E':
		drawLine(img, x+3*scale, y, x, y, col)
		drawLine(img, x, y, x, y+7*scale, col)
		drawLine(img, x, y+3*scale, x+2*scale, y+3*scale, col)
		drawLine(img, x, y+7*scale, x+3*scale, y+7*scale, col)
	case 'F':
		drawLine(img, x+3*scale, y, x, y, col)
		drawLine(img, x, y, x, y+7*scale, col)
		drawLine(img, x, y+3*scale, x+2*scale, y+3*scale, col)
	case 'G':
		drawLine(img, x+3*scale, y, x, y, col)
		drawLine(img, x, y, x, y+7*scale, col)
		drawLine(img, x, y+7*scale, x+3*scale, y+7*scale, col)
		drawLine(img, x+3*scale, y+7*scale, x+3*scale, y+4*scale, col)
		drawLine(img, x+3*scale, y+4*scale, x+2*scale, y+4*scale, col)
	case 'H':
		drawLine(img, x, y, x, y+7*scale, col)
		drawLine(img, x+3*scale, y, x+3*scale, y+7*scale, col)
		drawLine(img, x, y+3*scale, x+3*scale, y+3*scale, col)
	case 'I':
		drawLine(img, x+scale, y, x+2*scale, y, col)
		drawLine(img, x+1*scale, y, x+1*scale, y+7*scale, col)
		drawLine(img, x+scale, y+7*scale, x+2*scale, y+7*scale, col)
	case 'L':
		drawLine(img, x, y, x, y+7*scale, col)
		drawLine(img, x, y+7*scale, x+3*scale, y+7*scale, col)
	case 'N':
		drawLine(img, x, y, x, y+7*scale, col)
		drawLine(img, x, y, x+3*scale, y+7*scale, col)
		drawLine(img, x+3*scale, y, x+3*scale, y+7*scale, col)
	case 'O', '0':
		drawLine(img, x, y, x+3*scale, y, col)
		drawLine(img, x+3*scale, y, x+3*scale, y+7*scale, col)
		drawLine(img, x+3*scale, y+7*scale, x, y+7*scale, col)
		drawLine(img, x, y+7*scale, x, y, col)
	case 'P':
		drawLine(img, x, y, x, y+7*scale, col)
		drawLine(img, x, y, x+3*scale, y, col)
		drawLine(img, x+3*scale, y, x+3*scale, y+3*scale, col)
		drawLine(img, x+3*scale, y+3*scale, x, y+3*scale, col)
	case 'Q':
		drawLine(img, x, y, x+3*scale, y, col)
		drawLine(img, x+3*scale, y, x+3*scale, y+5*scale, col)
		drawLine(img, x+3*scale, y+5*scale, x+4*scale, y+7*scale, col)
		drawLine(img, x+3*scale, y+5*scale, x, y+5*scale, col)
		drawLine(img, x, y+5*scale, x, y, col)
	case 'R':
		drawLine(img, x, y, x, y+7*scale, col)
		drawLine(img, x, y, x+3*scale, y, col)
		drawLine(img, x+3*scale, y, x+3*scale, y+3*scale, col)
		drawLine(img, x+3*scale, y+3*scale, x, y+3*scale, col)
		drawLine(img, x, y+3*scale, x+3*scale, y+7*scale, col)
	case 'S', '5':
		drawLine(img, x+3*scale, y, x, y, col)
		drawLine(img, x, y, x, y+3*scale, col)
		drawLine(img, x, y+3*scale, x+3*scale, y+3*scale, col)
		drawLine(img, x+3*scale, y+3*scale, x+3*scale, y+7*scale, col)
		drawLine(img, x+3*scale, y+7*scale, x, y+7*scale, col)
	case 'T':
		drawLine(img, x, y, x+4*scale, y, col)
		drawLine(img, x+2*scale, y, x+2*scale, y+7*scale, col)
	case 'U':
		drawLine(img, x, y, x, y+7*scale, col)
		drawLine(img, x, y+7*scale, x+3*scale, y+7*scale, col)
		drawLine(img, x+3*scale, y+7*scale, x+3*scale, y, col)
	case 'V':
		drawLine(img, x, y, x+2*scale, y+7*scale, col)
		drawLine(img, x+2*scale, y+7*scale, x+4*scale, y, col)
	case 'W':
		drawLine(img, x, y, x+scale, y+7*scale, col)
		drawLine(img, x+scale, y+7*scale, x+2*scale, y+4*scale, col)
		drawLine(img, x+2*scale, y+4*scale, x+3*scale, y+7*scale, col)
		drawLine(img, x+3*scale, y+7*scale, x+4*scale, y, col)
	case 'X':
		drawLine(img, x, y, x+3*scale, y+7*scale, col)
		drawLine(img, x+3*scale, y, x, y+7*scale, col)
	case 'Y':
		drawLine(img, x, y, x+1*scale, y+3*scale, col)
		drawLine(img, x+1*scale, y+3*scale, x+1*scale, y+7*scale, col)
		drawLine(img, x+3*scale, y, x+1*scale, y+3*scale, col)
	case 'Z':
		drawLine(img, x, y, x+3*scale, y, col)
		drawLine(img, x+3*scale, y, x, y+7*scale, col)
		drawLine(img, x, y+7*scale, x+3*scale, y+7*scale, col)
	case '1':
		drawLine(img, x+1*scale, y, x+1*scale, y+7*scale, col)
		drawLine(img, x, y+1*scale, x+1*scale, y, col)
	case '2':
		drawLine(img, x, y, x+3*scale, y, col)
		drawLine(img, x+3*scale, y, x+3*scale, y+3*scale, col)
		drawLine(img, x+3*scale, y+3*scale, x, y+3*scale, col)
		drawLine(img, x, y+3*scale, x, y+7*scale, col)
		drawLine(img, x, y+7*scale, x+3*scale, y+7*scale, col)
	case '3':
		drawLine(img, x, y, x+3*scale, y, col)
		drawLine(img, x+3*scale, y, x+3*scale, y+7*scale, col)
		drawLine(img, x+3*scale, y+7*scale, x, y+7*scale, col)
		drawLine(img, x, y+3*scale, x+3*scale, y+3*scale, col)
	case '4':
		drawLine(img, x, y, x, y+4*scale, col)
		drawLine(img, x, y+4*scale, x+3*scale, y+4*scale, col)
		drawLine(img, x+2*scale, y, x+2*scale, y+7*scale, col)
	case '6':
		drawLine(img, x+3*scale, y, x, y, col)
		drawLine(img, x, y, x, y+7*scale, col)
		drawLine(img, x, y+7*scale, x+3*scale, y+7*scale, col)
		drawLine(img, x+3*scale, y+7*scale, x+3*scale, y+4*scale, col)
		drawLine(img, x+3*scale, y+4*scale, x, y+4*scale, col)
	case '7':
		drawLine(img, x, y, x+3*scale, y, col)
		drawLine(img, x+3*scale, y, x+1*scale, y+7*scale, col)
	case '9':
		drawLine(img, x, y, x+3*scale, y, col)
		drawLine(img, x+3*scale, y, x+3*scale, y+7*scale, col)
		drawLine(img, x, y, x, y+3*scale, col)
		drawLine(img, x, y+3*scale, x+3*scale, y+3*scale, col)
	case '-':
		drawLine(img, x, y+3*scale, x+3*scale, y+3*scale, col)
	case '.':
		for dy := 0; dy < scale; dy++ {
			for dx := 0; dx < scale; dx++ {
				img.Set(x+dx, y+6*scale+dy, col)
			}
		}
	case ':':
		for dy := 0; dy < scale; dy++ {
			for dx := 0; dx < scale; dx++ {
				img.Set(x+dx, y+2*scale+dy, col)
				img.Set(x+dx, y+5*scale+dy, col)
			}
		}
	case '=':
		drawLine(img, x, y+2*scale, x+3*scale, y+2*scale, col)
		drawLine(img, x, y+4*scale, x+3*scale, y+4*scale, col)
	case '+':
		drawLine(img, x+1*scale, y+1*scale, x+1*scale, y+5*scale, col)
		drawLine(img, x, y+3*scale, x+3*scale, y+3*scale, col)
	case '(':
		drawLine(img, x+2*scale, y, x, y+3*scale, col)
		drawLine(img, x, y+3*scale, x+2*scale, y+7*scale, col)
	case ')':
		drawLine(img, x, y, x+2*scale, y+3*scale, col)
		drawLine(img, x+2*scale, y+3*scale, x, y+7*scale, col)
	case '[':
		drawLine(img, x, y, x+2*scale, y, col)
		drawLine(img, x, y, x, y+7*scale, col)
		drawLine(img, x, y+7*scale, x+2*scale, y+7*scale, col)
	case ']':
		drawLine(img, x, y, x+2*scale, y, col)
		drawLine(img, x+2*scale, y, x+2*scale, y+7*scale, col)
		drawLine(img, x, y+7*scale, x+2*scale, y+7*scale, col)
	case '/':
		drawLine(img, x+3*scale, y, x, y+7*scale, col)
	case '\\':
		drawLine(img, x, y, x+3*scale, y+7*scale, col)
	case ' ':
		// Space - do nothing
	default:
		// For any other character, draw a simple box
		drawLine(img, x, y, x+3*scale, y, col)
		drawLine(img, x+3*scale, y, x+3*scale, y+7*scale, col)
		drawLine(img, x+3*scale, y+7*scale, x, y+7*scale, col)
		drawLine(img, x, y+7*scale, x, y, col)
	}
}

// worker processes heights from the jobs channel and sends results to the results channel.
func worker(jobs <-chan int, results chan<- HeightResult, wg *sync.WaitGroup, imgDir string, generatePDF bool) {
	defer wg.Done()
	for height := range jobs {
		result := processHeight(height, imgDir, generatePDF)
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

	fmt.Fprintf(f, "# Algebraic distance sum calculation (rational and quadratic)\n")
	fmt.Fprintf(f, "# Timestamp: %s\n", timestamp)
	fmt.Fprintf(f, "# Max height: %d\n", maxHeight)
	fmt.Fprintf(f, "# Height,DegreeType,Sum,Count,Average,PDFImagePath\n")

	return f, nil
}

func main() {
	// Parse command line arguments
	maxHeight := flag.Int("height", defaultHeight, "Maximum height to calculate")
	outputFile := flag.String("output", "", "Output file for results (default is stdout only)")
	numWorkers := flag.Int("workers", defaultWorkers, "Number of worker goroutines (default: number of CPU cores)")
	imgDir := flag.String("imgdir", defaultImgDir, "Directory for PDF images")
	skipPDF := flag.Bool("skip-pdf", false, "Skip PDF image generation")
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

	// Create image directory if generating PDFs
	if !*skipPDF {
		if err := os.MkdirAll(*imgDir, 0755); err != nil {
			fmt.Printf("Warning: could not create image directory %s: %v\n", *imgDir, err)
			*skipPDF = true
		}
	}

	fmt.Printf("Calculating sums for heights 1 to %d using %d workers\n", *maxHeight, workers)
	fmt.Printf("Analyzing both rational and quadratic algebraic numbers\n")
	if !*skipPDF {
		fmt.Printf("PDF images will be saved to %s/{rational,quadratic}\n", *imgDir)
	}
	startTime := time.Now()

	// Create job and result channels
	jobs := make(chan int, *maxHeight)
	results := make(chan HeightResult, *maxHeight)

	// Start worker pool
	var wg sync.WaitGroup
	for w := 1; w <= workers; w++ {
		wg.Add(1)
		go worker(jobs, results, &wg, *imgDir, !*skipPDF)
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
		quadraticSumFloat, _ := result.Sum.Float64()
		rationalSumFloat, _ := result.RationalSum.Float64()

		// Display results for quadratic algebraic numbers
		fmt.Printf("Height %d (Quadratic): Sum = %.6f, Count = %d, Average = %.6f",
			result.Height, quadraticSumFloat, result.Count, result.Average)

		if !*skipPDF && result.ImgPath != "" {
			fmt.Printf(", PDF: %s", result.ImgPath)
		}
		fmt.Println()

		// Display results for rational numbers
		fmt.Printf("Height %d (Rational): Sum = %.6f, Count = %d, Average = %.6f",
			result.Height, rationalSumFloat, result.RationalCount, result.RationalAverage)

		if !*skipPDF && result.RationalImgPath != "" {
			fmt.Printf(", PDF: %s", result.RationalImgPath)
		}
		fmt.Println()

		// Write to file if specified
		if f != nil {
			// Quadratic results
			quadImgPath := result.ImgPath
			if quadImgPath == "" {
				quadImgPath = "N/A"
			}
			fmt.Fprintf(f, "%d,quadratic,%.15f,%d,%.15f,%s\n",
				result.Height, quadraticSumFloat, result.Count, result.Average, quadImgPath)

			// Rational results
			ratImgPath := result.RationalImgPath
			if ratImgPath == "" {
				ratImgPath = "N/A"
			}
			fmt.Fprintf(f, "%d,rational,%.15f,%d,%.15f,%s\n",
				result.Height, rationalSumFloat, result.RationalCount, result.RationalAverage, ratImgPath)
		}
	}

	elapsedTime := time.Since(startTime)
	fmt.Printf("\nTotal calculation time: %s\n", elapsedTime)
}
