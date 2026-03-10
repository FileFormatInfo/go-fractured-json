package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type testCase struct {
	Name    string      `json:"name"`
	Before  string      `json:"before"`
	After   string      `json:"after"`
	Options caseOptions `json:"options"`
}

type caseOptions struct {
	MaxTotalLineLength         *int   `json:"maxTotalLineLength"`
	MaxInlineComplexity        *int   `json:"maxInlineComplexity"`
	MaxTableRowComplexity      *int   `json:"maxTableRowComplexity"`
	AlwaysExpandDepth          *int   `json:"alwaysExpandDepth"`
	SimpleBracketPadding       *bool  `json:"simpleBracketPadding"`
	ColonBeforePropNamePadding *bool  `json:"colonBeforePropNamePadding"`
	AllowTrailingCommas        *bool  `json:"allowTrailingCommas"`
	PreserveBlankLines         *bool  `json:"preserveBlankLines"`
	CommentPolicy              string `json:"commentPolicy"`
	NumberListAlignment        string `json:"numberListAlignment"`
	JSONEolStyle               string `json:"jsonEolStyle"`
}

func main() {
	rootFlag := flag.String("root", "", "Path to go-fractured-json repo root")
	fjFlag := flag.String("fracturedjson", "", "Path to FracturedJson repo root (contains Cli/Cli.csproj)")
	onlyFlag := flag.String("only", "", "Optional case name filter")
	flag.Parse()

	root, err := resolveRoot(*rootFlag)
	if err != nil {
		fatal(err)
	}

	fjRoot := *fjFlag
	if fjRoot == "" {
		fjRoot = filepath.Clean(filepath.Join(root, "..", "FracturedJson"))
	}
	cliProj := filepath.Join(fjRoot, "Cli", "Cli.csproj")
	if _, err := os.Stat(cliProj); err != nil {
		fatal(fmt.Errorf("could not find C# CLI project at %s", cliProj))
	}

	if _, err := exec.LookPath("dotnet"); err != nil {
		fatal(errors.New("dotnet was not found in PATH; install .NET SDK to regenerate golden files"))
	}

	casesPath := filepath.Join(root, "testdata", "cases.json")
	cases, err := readCases(casesPath)
	if err != nil {
		fatal(err)
	}

	count := 0
	for _, c := range cases {
		if *onlyFlag != "" && c.Name != *onlyFlag {
			continue
		}
		if err := regenCase(root, cliProj, c); err != nil {
			fatal(fmt.Errorf("case %s failed: %w", c.Name, err))
		}
		count++
		fmt.Printf("regenerated %s -> %s\n", c.Before, c.After)
	}

	if count == 0 {
		if *onlyFlag != "" {
			fatal(fmt.Errorf("no case matched --only=%s", *onlyFlag))
		}
		fmt.Println("no cases found")
		return
	}

	fmt.Printf("done: %d file(s) regenerated\n", count)
}

func resolveRoot(rootFlag string) (string, error) {
	if rootFlag != "" {
		return filepath.Abs(rootFlag)
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(wd, "go.mod")); err == nil {
			if _, err := os.Stat(filepath.Join(wd, "testdata", "cases.json")); err == nil {
				return wd, nil
			}
		}
		next := filepath.Dir(wd)
		if next == wd {
			break
		}
		wd = next
	}
	return "", errors.New("could not locate repo root; pass --root")
}

func readCases(path string) ([]testCase, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var out []testCase
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return out, nil
}

func regenCase(root string, cliProj string, c testCase) error {
	inPath := filepath.Join(root, "testdata", c.Before)
	outPath := filepath.Join(root, "testdata", c.After)

	args := []string{"run", "--project", cliProj, "--", inPath, "-o", outPath}
	args = append(args, cliArgs(c.Options)...)

	cmd := exec.Command("dotnet", args...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return errors.New(msg)
	}
	return nil
}

func cliArgs(o caseOptions) []string {
	args := make([]string, 0, 12)
	if o.MaxTotalLineLength != nil {
		args = append(args, "--MaxTotalLineLength", fmt.Sprint(*o.MaxTotalLineLength))
	}
	if o.MaxInlineComplexity != nil {
		args = append(args, "--MaxInlineComplexity", fmt.Sprint(*o.MaxInlineComplexity))
	}
	if o.AlwaysExpandDepth != nil {
		args = append(args, "--AlwaysExpandDepth", fmt.Sprint(*o.AlwaysExpandDepth))
	}
	if o.MaxTableRowComplexity != nil {
		args = append(args, "--MaxTableRowComplexity", fmt.Sprint(*o.MaxTableRowComplexity))
	}
	if o.SimpleBracketPadding != nil && *o.SimpleBracketPadding {
		args = append(args, "--SimpleBracketPadding")
	}
	if o.ColonBeforePropNamePadding != nil && *o.ColonBeforePropNamePadding {
		args = append(args, "--ColonBeforePropNamePadding")
	}
	if o.AllowTrailingCommas != nil && *o.AllowTrailingCommas {
		args = append(args, "--AllowTrailingCommas")
	}
	if o.PreserveBlankLines != nil && *o.PreserveBlankLines {
		args = append(args, "--PreserveBlankLines")
	}
	if o.CommentPolicy != "" {
		switch strings.ToLower(o.CommentPolicy) {
		case "preserve":
			args = append(args, "--CommentPolicy", "Preserve")
		case "remove":
			args = append(args, "--CommentPolicy", "Remove")
		case "error", "treataserror":
			args = append(args, "--CommentPolicy", "TreatAsError")
		}
	}
	if o.NumberListAlignment != "" {
		switch strings.ToLower(o.NumberListAlignment) {
		case "left":
			args = append(args, "--NumberListAlignment", "Left")
		case "right":
			args = append(args, "--NumberListAlignment", "Right")
		case "decimal":
			args = append(args, "--NumberListAlignment", "Decimal")
		case "normalize":
			args = append(args, "--NumberListAlignment", "Normalize")
		}
	}
	if o.JSONEolStyle != "" {
		switch strings.ToLower(o.JSONEolStyle) {
		case "lf":
			args = append(args, "--JsonEolStyle", "Lf")
		case "crlf":
			args = append(args, "--JsonEolStyle", "Crlf")
		case "default":
			args = append(args, "--JsonEolStyle", "Default")
		}
	}
	return args
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
