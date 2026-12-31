package boardgen

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/AurielSolaris/runescript/internal/boards"
	"github.com/AurielSolaris/runescript/internal/checker"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
)

type Format string

const (
	Assembly Format = "asm"
	Object   Format = "obj"
	ELF      Format = "elf"
)

func (f Format) Extension() string {
	switch f {
	case Assembly:
		return ".s"
	case Object:
		return ".o"
	case ELF:
		return ".elf"
	default:
		return ""
	}
}

type targetBackend struct {
	chipDefines, linker string
}

var backends = map[string]targetBackend{
	"rp2040": {linker: rp2Linker},
	"rp2350": {chipDefines: "#define RUNE_RP2350 1\n", linker: rp2Linker},
}

// Plan holds a checked target program before the external toolchain runs.
type Plan struct {
	board   boards.Board
	backend targetBackend
	site    diagnostics.Span
	source  string
}

// Prepare selects the board and validates the target subset without requiring
// a cross toolchain. The CLI board, when supplied, must agree with the source.
func Prepare(info *checker.Info, id string) (*Plan, error) {
	site := info.Entry.Name.Span
	if info.Board != nil {
		site = info.Board.Site
		if id != "" && id != info.Board.ID {
			return nil, boardError(site, "source board %q conflicts with requested board %q", info.Board.ID, id)
		}
		id = info.Board.ID
	}
	if id == "" {
		return nil, diagnostics.New(diagnostics.TargetBoard, site, "no board selected").
			WithHelp("add boards.compile(\"pico\") as the first statement of main, or pass --board pico")
	}
	board, ok := boards.Lookup(id)
	if !ok {
		return nil, boardError(site, "unknown board %q (supported: %s)", id, strings.Join(boards.IDs(), ", "))
	}
	if err := board.Validate(); err != nil {
		return nil, boardError(site, "%v", err)
	}
	backend, ok := backends[board.Backend]
	if !ok {
		return nil, boardError(site, "board %s requires unavailable backend %q", board.ID, board.Backend)
	}
	if ds := info.InlineNativeDiagnostics(board.ID); len(ds) != 0 {
		return nil, ds[0]
	}
	if info.DOM {
		return nil, boardError(info.DOMUses[0].Span, "browser modules are unsupported on %s", board.ID)
	}
	if len(info.ExternDecls) != 0 {
		return nil, boardError(info.ExternDecls[0].Decl.Span, "JavaScript extern declarations are unsupported on %s", board.ID)
	}
	body, err := emit(ir.Lower(info), board)
	if err != nil {
		return nil, err
	}
	return &Plan{board: board, backend: backend, site: site, source: rp2Runtime(board, backend.chipDefines) + "\n" + body}, nil
}

// Build emits assembly, a relocatable ARM object or an SRAM-linked ELF.
// All toolchain inputs and intermediate outputs are confined to a temp directory.
func (p *Plan) Build(format Format) ([]byte, error) {
	if format.Extension() == "" {
		return nil, boardError(p.site, "unknown board artifact %q (expected asm, obj or elf)", format)
	}
	clang, err := p.tool("clang")
	if err != nil {
		return nil, err
	}
	var lld string
	if format == ELF {
		if lld, err = p.tool("ld.lld"); err != nil {
			return nil, err
		}
	}
	dir, err := os.MkdirTemp("", "runescript-board-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, "firmware.c"), []byte(p.source), 0o600); err != nil {
		return nil, err
	}
	args := []string{"--target=" + p.board.Triple, "-mcpu=" + p.board.CPU, "-mthumb"}
	cflags := []string{"-std=gnu11", "-Os", "-ffreestanding", "-fno-builtin", "-fno-stack-protector",
		"-fno-optimize-sibling-calls", "-fno-unwind-tables", "-fno-asynchronous-unwind-tables",
		"-fstack-usage", "-S", "firmware.c", "-o", "firmware.s"}
	if err := p.command(dir, "compile ARM assembly", clang, append(args, cflags...)...); err != nil {
		return nil, err
	}
	if err := p.checkStack(dir); err != nil {
		return nil, err
	}
	file := "firmware.s"
	if format == Object || format == ELF {
		file = "firmware.o"
		if err := p.command(dir, "assemble ARM object", clang, append(args, "-c", "firmware.s", "-o", file)...); err != nil {
			return nil, err
		}
	}
	if format == ELF {
		if err := os.WriteFile(filepath.Join(dir, "sram.ld"), []byte(p.backend.linker), 0o600); err != nil {
			return nil, err
		}
		file = "firmware.elf"
		if err := p.command(dir, "link SRAM firmware ELF", lld, "-flavor", "gnu", "-m", "armelf",
			fmt.Sprintf("--defsym=SRAM_ORIGIN=%d", p.board.SRAMStart),
			fmt.Sprintf("--defsym=SRAM_LENGTH=%d", p.board.SRAMBytes),
			fmt.Sprintf("--defsym=STACK_LENGTH=%d", p.board.StackBytes),
			"--fatal-warnings", "-T", "sram.ld", "firmware.o", "-o", file); err != nil {
			return nil, err
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		return nil, boardError(p.site, "%s toolchain did not produce %s: %v", p.board.ID, file, err)
	}
	if len(data) == 0 {
		return nil, boardError(p.site, "%s toolchain produced an empty %s", p.board.ID, file)
	}
	return data, nil
}

func (p *Plan) tool(name string) (string, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return "", diagnostics.New(diagnostics.TargetBoard, p.site, "%s toolchain is missing %s: %v", p.board.ID, name, err).
			WithHelp("install LLVM Clang and LLD with ARM target support and add them to PATH")
	}
	return path, nil
}

func (p *Plan) command(dir, stage, tool string, args ...string) error {
	cmd := exec.Command(tool, args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		return boardError(p.site, "%s: could not %s with %s: %v\n%s", p.board.ID, stage, filepath.Base(tool), err, strings.TrimSpace(string(output)))
	}
	return nil
}

func (p *Plan) checkStack(dir string) error {
	data, err := os.ReadFile(filepath.Join(dir, "firmware.su"))
	if err != nil {
		return boardError(p.site, "%s: could not read Clang stack usage: %v", p.board.ID, err)
	}
	// Recursion has already been rejected. Summing all emitted frames
	// conservatively bounds any call chain, with room for exception entry.
	const exceptionReserve = 256
	total := uint64(exceptionReserve)
	report := strings.TrimSpace(string(data))
	for _, line := range strings.Split(report, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[2] != "static" {
			return boardError(p.site, "%s: cannot bound stack usage from Clang report %q", p.board.ID, line)
		}
		size, err := strconv.ParseUint(fields[1], 10, 32)
		if err != nil {
			return boardError(p.site, "%s: invalid Clang stack usage %q", p.board.ID, line)
		}
		total += size
	}
	if total > uint64(p.board.StackBytes) {
		return boardError(p.site, "%s: firmware needs up to %d stack bytes, exceeding the %d-byte reservation", p.board.ID, total, p.board.StackBytes)
	}
	return nil
}
