# sumAlg - Quadratic Algebraic Number Gap Calculator

This program calculates the smallest, median, and largest gaps between algebraic numbers of a given height using 128-bit precision. It also calculates the exponent T where gap size = H^(-T).

## Specification

For each height H, the program:
1. Considers all quadratic equations of the form ax² + bx + c = 0 where:
   - a > 0
   - b ranges from -H to H
   - c ranges from -H to H (excluding 0)
   - all coefficients are integers with absolute value ≤ H
2. Calculates the real roots of these equations using 128-bit precision
3. Sorts all the roots in ascending order
4. Calculates the gaps between adjacent roots
5. Reports the smallest, median, and largest gaps
6. Calculates the exponent T for each gap, where gap = H^(-T)

The program also performs the same calculation for rational numbers (linear equations of the form px + q = 0).

## Understanding the T Exponent

For a gap of size g at height H (where H > 1), the program calculates T such that:
- g = H^(-T)

This helps analyze how the gap size scales with height. Taking logarithms:
- T = -log_H(g) = -ln(g)/ln(H)

A larger T value means a smaller gap relative to the height.

For the special case of height H=1, where H^(-T) = 1 for any T, the program uses:
- T = -log2(g)

This gives a meaningful value even when H=1.

## Usage

```
go run main.go -height=10 -output=results.csv -workers=4
```

Where:
- `-height` specifies the maximum height to calculate (default is 10)
- `-output` specifies a file to save the results (optional, CSV format)
- `-workers` specifies the number of worker goroutines (default is number of CPU cores)

## Example Output

```
Calculating gaps for heights 1 to 5 using 4 workers
Analyzing both rational and quadratic algebraic numbers
Height 2 (Quadratic): Count = 44
  Gaps: Smallest = 0.000000000 (T = ∞), Median = 0.048725599 (T = 4.3598), Largest = 0.732050808 (T = 0.4513)
Height 2 (Rational): Count = 16
  Gaps: Smallest = 0.000000000 (T = ∞), Median = 0.000000000 (T = ∞), Largest = 1.000000000 (T = 0.0000)
...
```

The T value shows how the gap scales with height. For example, a median gap with T=4.3598 at height 2 means the gap is approximately 2^(-4.3598) in size.

## CSV Output Format

The CSV output includes the following columns:
- Height
- DegreeType (quadratic or rational)
- Count
- SmallestGap
- MedianGap
- LargestGap
- SmallestGapExponent (T value for smallest gap)
- MedianGapExponent (T value for median gap)
- LargestGapExponent (T value for largest gap)