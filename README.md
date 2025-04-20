# sumAlg - Quadratic Algebraic Distance Calculator

This program calculates and sums the distances of quadratic algebraic numbers to their nearest integers using 128-bit precision.

## Specification

For each height H, the program:
1. Considers all quadratic equations of the form ax² + bx + c = 0 where:
   - a > 0
   - b ranges from -H to H
   - c ranges from -H to H (excluding 0)
   - all coefficients are integers with absolute value ≤ H
2. Calculates the real roots of these equations using 128-bit precision
3. For each root, computes ||q|| - the distance to the nearest integer
4. Sums these distances

## Usage

```
go run main.go -height=10 -output=results.csv -workers=4 -imgdir=cdf_images
```

Where:
- `-height` specifies the maximum height to calculate (default is 10)
- `-output` specifies a file to save the results (optional, CSV format)
- `-workers` specifies the number of worker goroutines (default is number of CPU cores)
- `-imgdir` specifies the directory for CDF images (default is "cdf_images")
- `-skip-cdf` can be used to skip CDF image generation

## Example

```
Calculating sums for heights 1 to 5
Height 1: Sum = 1.527864, Count = 6, Average = 0.254644
Height 2: Sum = 10.662694, Count = 44, Average = 0.242334
Height 3: Sum = 35.520216, Count = 142, Average = 0.250142
...
```

## Visualization

The repository includes a Python script for visualizing the results:

```
python visualize.py results.csv
```

This generates a PNG file with graphs showing:
- Sum of distances vs. height
- Number of quadratics vs. height
- Average distance vs. height

Required Python packages:
- pandas
- matplotlib
- numpy