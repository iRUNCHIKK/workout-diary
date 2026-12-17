package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type result struct {
	name    string
	percent float64
	testErr error
}

func coverage(profile string) (float64, int, int, error) {
	f, err := os.Open(profile)
	if err != nil {
		return 0, 0, 0, err
	}
	defer f.Close()
	var total, covered int
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := s.Text()
		if strings.HasPrefix(line, "mode:") || strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			continue
		}
		// Generated protobuf plumbing is excluded from the application coverage threshold.
		if strings.HasSuffix(fields[0], ".pb.go") {
			continue
		}
		statements, e1 := strconv.Atoi(fields[1])
		hits, e2 := strconv.Atoi(fields[2])
		if e1 != nil || e2 != nil {
			continue
		}
		total += statements
		if hits > 0 {
			covered += statements
		}
	}
	if err := s.Err(); err != nil {
		return 0, 0, 0, err
	}
	if total == 0 {
		return 0, 0, 0, fmt.Errorf("coverage profile contains no statements")
	}
	return float64(covered) * 100 / float64(total), covered, total, nil
}

func run(root, service string, threshold float64) result {
	dir := filepath.Join(root, service)
	profile := "coverage.out"
	cmd := exec.Command("go", "test", "./...", "-coverprofile="+profile)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	err := cmd.Run()
	pct, hit, total, covErr := coverage(filepath.Join(dir, profile))
	fmt.Printf("\n%s coverage: %.1f%% (%d/%d statements); required: %.1f%%\n", service, pct, hit, total, threshold)
	if covErr != nil {
		fmt.Printf("Could not read %s coverage: %v\n", service, covErr)
	}
	return result{name: service, percent: pct, testErr: errorsJoin(err, covErr)}
}

func errorsJoin(a, b error) error {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	return fmt.Errorf("tests: %v; coverage: %w", a, b)
}

func main() {
	threshold := 50.0
	if len(os.Args) > 1 {
		v, err := strconv.ParseFloat(os.Args[1], 64)
		if err != nil || v < 0 || v > 100 {
			fmt.Fprintln(os.Stderr, "threshold must be between 0 and 100")
			os.Exit(2)
		}
		threshold = v
	}
	root, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	// The tool is launched from the workout module so Go can resolve its
	// go.mod. In that case the project root is the parent directory.
	if filepath.Base(root) == "workout" {
		root = filepath.Dir(root)
	}
	results := []result{run(root, "workout", threshold), run(root, "stats", threshold)}
	failed := false
	for _, r := range results {
		if r.testErr != nil || r.percent < threshold {
			failed = true
			fmt.Printf("FAIL: %s does not meet the coverage requirement\n", r.name)
		} else {
			fmt.Printf("PASS: %s meets the coverage requirement\n", r.name)
		}
	}
	if failed {
		os.Exit(1)
	}
}
