#!/usr/bin/env python3
"""
Visualization script for sumAlg results
"""

import sys
import pandas as pd
import matplotlib.pyplot as plt
import numpy as np

def main():
    """Main function"""
    if len(sys.argv) < 2:
        print("Usage: python visualize.py <results.csv>")
        sys.exit(1)
    
    # Read CSV file
    filename = sys.argv[1]
    try:
        # Skip comment lines (starting with #)
        df = pd.read_csv(filename, comment='#')
    except Exception as e:
        print(f"Error reading file {filename}: {e}")
        sys.exit(1)
    
    # Create figure with multiple plots
    fig, (ax1, ax2, ax3) = plt.subplots(3, 1, figsize=(10, 12))
    fig.suptitle('Algebraic Quadratics Distance Analysis')
    
    # Plot 1: Sum vs Height
    ax1.plot(df['Height'], df['Sum'], 'o-', color='blue')
    ax1.set_xlabel('Height')
    ax1.set_ylabel('Sum')
    ax1.set_title('Sum of Distances vs Height')
    ax1.grid(True)
    
    # Plot 2: Count vs Height
    ax2.plot(df['Height'], df['Count'], 'o-', color='green')
    ax2.set_xlabel('Height')
    ax2.set_ylabel('Count')
    ax2.set_title('Number of Quadratics vs Height')
    ax2.grid(True)
    
    # Plot 3: Average vs Height
    ax3.plot(df['Height'], df['Average'], 'o-', color='red')
    ax3.set_xlabel('Height')
    ax3.set_ylabel('Average')
    ax3.set_title('Average Distance vs Height')
    ax3.grid(True)
    
    # Add horizontal line at y=0.25 to the Average plot
    ax3.axhline(y=0.25, color='black', linestyle='--', alpha=0.7)
    ax3.text(df['Height'].min(), 0.252, 'y = 0.25', fontsize=10)
    
    plt.tight_layout(rect=[0, 0, 1, 0.95])
    
    # Save figure
    output_filename = filename.replace('.csv', '.png')
    plt.savefig(output_filename)
    print(f"Visualization saved as {output_filename}")
    
    # Compute trend for average
    if len(df) > 5:
        x = df['Height'].values
        y = df['Average'].values
        z = np.polyfit(x, y, 1)
        p = np.poly1d(z)
        print(f"Average trend: {p}")
        
        # Check convergence to 0.25
        if abs(p[0]) < 0.001:
            print("The average appears to be converging to a constant value.")
            avg_last_5 = np.mean(df['Average'].tail(5))
            print(f"Average of last 5 points: {avg_last_5:.6f}")

if __name__ == "__main__":
    main()