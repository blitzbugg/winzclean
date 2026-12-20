package analyzer

import (
	"fmt"
	"testing"

	"github.com/blitzbugg/winzclean/internal/scanner"
)

func BenchmarkClassifier(b *testing.B) {
	classifier := NewClassifier()

	entries := []scanner.Entry{
		{
			Path:  `D:\projects\node_modules`,
			IsDir: true,
		},
		{
			Path:  `D:\.pnpm-store`,
			IsDir: true,
		},
		{
			Path:  `D:\Windows`,
			IsDir: true,
		},
		{
			Path:  `D:\custom`,
			IsDir: true,
		},
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		classifier.Classify(
			entries[i%len(entries)],
		)
	}
}

func BenchmarkProtectionPolicy(b *testing.B) {
	policy := NewProtectionPolicy()

	entry := scanner.Entry{
		Path:  `D:\projects\node_modules`,
		IsDir: true,
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		policy.Check(entry)
	}
}

func BenchmarkAnalyzerAssessment(b *testing.B) {
	engine := NewAnalyzer()

	entry := scanner.Entry{
		Path:  `D:\projects\node_modules`,
		Size:  1024 * 1024,
		IsDir: true,
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		engine.Assess(entry)
	}
}

func BenchmarkDiscovery(b *testing.B) {
	for _, count := range []int{
		100,
		1000,
		10000,
	} {
		b.Run(fmt.Sprintf("%d_entries", count), func(b *testing.B) {
			engine := NewDiscoveryEngine()

			result := &scanner.Result{
				Path:     `D:\projects`,
				Complete: true,
				Entries: make(
					[]scanner.Entry,
					0,
					count,
				),
			}

			for i := 0; i < count; i++ {
				name := fmt.Sprintf("directory-%d", i)

				result.Entries = append(
					result.Entries,
					scanner.Entry{
						Name:  name,
						Path:  `D:\projects\` + name,
						Size:  1024,
						IsDir: true,
					},
				)

				result.TotalBytes += 1024
			}

			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				if _, err := engine.Discover(result); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
