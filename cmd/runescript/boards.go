package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/AurielSolaris/runescript/internal/boardgen"
	"github.com/AurielSolaris/runescript/internal/boards"
	"github.com/AurielSolaris/runescript/internal/driver"
)

func listBoards(out io.Writer) {
	for _, id := range boards.IDs() {
		board, _ := boards.Lookup(id)
		fmt.Fprintf(out, "%s\t%s\t%s (%s)\n", id, board.Name, board.CPU, board.Triple)
	}
}

func buildBoard(in driver.Input, board string, format boardgen.Format, output string, stderr io.Writer) int {
	info, ds, err := driver.CheckInput(in)
	if len(ds) != 0 {
		report(stderr, ds)
		return exitCompileError
	}
	if err != nil {
		fmt.Fprintf(stderr, "runescript: %v\n", err)
		return exitUsage
	}
	for _, file := range info.Program.Files {
		source := file.Source.Name
		if !filepath.IsAbs(source) {
			source = filepath.Join(info.Program.Dir, filepath.FromSlash(source))
		}
		if !file.Bundled && same(source, output) {
			fmt.Fprintf(stderr, "runescript: the output file %s would overwrite source %s; choose another with -o\n", output, source)
			return exitUsage
		}
	}
	plan, err := boardgen.Prepare(info, board)
	if err != nil {
		return reportCompileError(stderr, err)
	}
	image, err := plan.Build(format)
	if err != nil {
		return reportCompileError(stderr, err)
	}
	if err := writeBoardArtifact(output, image); err != nil {
		fmt.Fprintf(stderr, "runescript: write board artifact: %v\n", err)
		return exitUsage
	}
	return 0
}

func writeBoardArtifact(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".runescript-board-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}
