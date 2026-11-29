package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func buildFakeRcloneBinary(t *testing.T) string {
	t.Helper()
	srcDir := t.TempDir()
	binName := "fake-rclone"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	binPath := filepath.Join(srcDir, binName)
	mainSrc := `package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"time"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Println("rclone v1.73.4-fake")
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "lsjson" {
		if delay := os.Getenv("FAKE_RCLONE_SLEEP_MS"); delay != "" {
			if ms, err := strconv.Atoi(delay); err == nil && ms > 0 {
				time.Sleep(time.Duration(ms) * time.Millisecond)
			}
		}
		if path := os.Getenv("FAKE_RCLONE_LSJSON_FILE"); path != "" {
			f, err := os.Open(path)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			defer f.Close()
			_, _ = io.Copy(os.Stdout, f)
			if slow := os.Getenv("FAKE_RCLONE_AFTER_SLEEP_MS"); slow != "" {
				if ms, err := strconv.Atoi(slow); err == nil && ms > 0 {
					time.Sleep(time.Duration(ms) * time.Millisecond)
				}
			}
		}
		if code := os.Getenv("FAKE_RCLONE_EXIT"); code != "" {
			if c, err := strconv.Atoi(code); err == nil && c != 0 {
				fmt.Fprintln(os.Stderr, os.Getenv("FAKE_RCLONE_STDERR"))
				os.Exit(c)
			}
		}
		return
	}
	fmt.Fprintln(os.Stderr, "unsupported fake command")
	os.Exit(2)
}
`
	if err := os.WriteFile(filepath.Join(srcDir, "go.mod"), []byte("module fake-rclone\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "main.go"), []byte(mainSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "build", "-o", binPath, ".")
	cmd.Dir = srcDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fake rclone: %v\n%s", err, out)
	}
	return binPath
}

// buildControlledLSJSON builds a valid rclone lsjson array from the same logical
// directory entries (1 dir + count-1 files) with fixed item serialization and
// configurable padding before the final item/closing bracket so the byte
// browseByteLimit cutoff lands at an exact structural boundary.
func buildControlledLSJSON(t *testing.T, count int, targetCutoff string) ([]byte, int) {
	t.Helper()
	// Each item is ~1100 bytes in JSON (via ignored opaque ID field) while its
	// Name is short (~16 bytes), so entryBytes stays < 1 MiB and count < 10000
	// while raw JSON crosses browseByteLimit (8 MiB).
	metaPad := strings.Repeat("m", 1024)
	makeItem := func(idx int, isDir bool) string {
		prefix := "file"
		if isDir {
			prefix = "dir"
		}
		// Keep last item slightly shorter or standard; idx 0 is a dir so sorting puts it first.
		return fmt.Sprintf(`{"Path":"%s-%05d.dat","Name":"%s-%05d.dat","ID":"%s","Size":%d,"IsDir":%t,"ModTime":"2026-11-29T00:00:00Z"}`,
			prefix, idx, prefix, idx, metaPad, 100+idx, isDir)
	}

	var prefixBuf bytes.Buffer
	prefixBuf.WriteByte('[')
	included := 0
	for i := 0; i < count-1; i++ {
		item := makeItem(i, i == 0)
		// Leave headroom near browseByteLimit for the final boundary arrangement.
		if prefixBuf.Len()+1+len(item) > browseByteLimit-2000 {
			break
		}
		if i > 0 {
			prefixBuf.WriteByte(',')
		}
		prefixBuf.WriteString(item)
		included++
	}

	lastItem := makeItem(included, false)
	// We want the SAME logical list of (included + 1) entries:
	//   [ item_0, ..., item_{included-1}, <comma>, lastItem ]
	// Adjust insignificant JSON whitespace before `,` or before `]` or adjust
	// harmless whitespace inside `{"Name": ...}`? No, even cleaner: valid JSON
	// permits whitespace before/after commas and brackets! Let's check exact byte offsets!
	prefix := prefixBuf.Bytes()
	switch targetCutoff {
	case "inside-entry":
		// Put browseByteLimit right in the middle of lastItem (all previous entries fit).
		// Pad whitespace after comma so lastItem straddles browseByteLimit.
		pad := browseByteLimit - len(prefix) - 1 - len(lastItem)/2
		if pad < 0 {
			t.Fatalf("negative pad for inside-entry: %d", pad)
		}
		var out bytes.Buffer
		out.Write(prefix)
		out.WriteByte(',')
		out.Write(bytes.Repeat([]byte{' '}, pad))
		out.WriteString(lastItem)
		out.WriteByte(']')
		return out.Bytes(), included

	case "between-entries-after-brace":
		// Byte browseByteLimit is '}' of the entry right before lastItem; byte browseByteLimit+1 is ','.
		// Put leading spaces after '[' so len(prefix) == browseByteLimit!
		leadPad := browseByteLimit - len(prefix)
		if leadPad < 0 {
			t.Fatalf("negative leadPad: %d", leadPad)
		}
		var out bytes.Buffer
		out.WriteByte('[')
		out.Write(bytes.Repeat([]byte{' '}, leadPad))
		out.Write(prefix[1:]) // starts with item_0 and ends with '}'
		out.WriteByte(',')
		out.WriteString(lastItem)
		out.WriteByte(']')
		if out.Bytes()[browseByteLimit-1] != '}' || out.Bytes()[browseByteLimit] != ',' {
			t.Fatalf("boundary check failed: %q %q", out.Bytes()[browseByteLimit-1], out.Bytes()[browseByteLimit])
		}
		return out.Bytes(), included

	case "between-entries-after-comma":
		// Byte browseByteLimit is ',' (followed by spaces then lastItem).
		leadPad := browseByteLimit - len(prefix) - 1
		if leadPad < 0 {
			t.Fatalf("negative leadPad: %d", leadPad)
		}
		var out bytes.Buffer
		out.WriteByte('[')
		out.Write(bytes.Repeat([]byte{' '}, leadPad))
		out.Write(prefix[1:])
		out.WriteByte(',')
		out.WriteString("   ")
		out.WriteString(lastItem)
		out.WriteByte(']')
		if out.Bytes()[browseByteLimit-1] != ',' {
			t.Fatalf("boundary check failed: got %q", out.Bytes()[browseByteLimit-1])
		}
		return out.Bytes(), included

	case "array-close-boundary":
		// All (included+1) entries complete by byte browseByteLimit; byte browseByteLimit+1 is ']'.
		var base bytes.Buffer
		base.Write(prefix[1:])
		base.WriteByte(',')
		base.WriteString(lastItem)
		leadPad := browseByteLimit - 1 - base.Len()
		if leadPad < 0 {
			t.Fatalf("negative leadPad for array-close-boundary: %d", leadPad)
		}
		var out bytes.Buffer
		out.WriteByte('[')
		out.Write(bytes.Repeat([]byte{' '}, leadPad))
		out.Write(base.Bytes())
		out.WriteByte(']')
		if out.Len() != browseByteLimit+1 || out.Bytes()[browseByteLimit-1] != '}' || out.Bytes()[browseByteLimit] != ']' {
			t.Fatalf("array-close boundary mismatch: len=%d bytes=%q%q", out.Len(), out.Bytes()[browseByteLimit-1], out.Bytes()[browseByteLimit])
		}
		return out.Bytes(), included + 1

	case "exact-budget-closed":
		// Total JSON including ']' fits within browseByteLimit (trailing newline is 1 byte past).
		var base bytes.Buffer
		base.Write(prefix[1:])
		base.WriteByte(',')
		base.WriteString(lastItem)
		base.WriteByte(']')
		leadPad := browseByteLimit - 1 - base.Len()
		var out bytes.Buffer
		out.WriteByte('[')
		out.Write(bytes.Repeat([]byte{' '}, leadPad))
		out.Write(base.Bytes())
		out.WriteByte('\n')
		if out.Bytes()[browseByteLimit-1] != ']' {
			t.Fatalf("exact-budget mismatch: %q", out.Bytes()[browseByteLimit-1])
		}
		return out.Bytes(), included + 1

	default:
		t.Fatalf("unknown cutoff mode %q", targetCutoff)
		return nil, 0
	}
}

func setFakeRcloneEnv(t *testing.T, fixturePath, exitCode, stderrText string, sleepMS, afterSleepMS int) {
	t.Helper()
	t.Setenv("FAKE_RCLONE_LSJSON_FILE", fixturePath)
	t.Setenv("FAKE_RCLONE_EXIT", exitCode)
	t.Setenv("FAKE_RCLONE_STDERR", stderrText)
	if sleepMS > 0 {
		t.Setenv("FAKE_RCLONE_SLEEP_MS", strconv.Itoa(sleepMS))
	} else {
		t.Setenv("FAKE_RCLONE_SLEEP_MS", "")
	}
	if afterSleepMS > 0 {
		t.Setenv("FAKE_RCLONE_AFTER_SLEEP_MS", strconv.Itoa(afterSleepMS))
	} else {
		t.Setenv("FAKE_RCLONE_AFTER_SLEEP_MS", "")
	}
}

func TestBrowseTruncatedErrorClassification(t *testing.T) {
	dec := json.NewDecoder(strings.NewReader(`[{"Name":"a"},`))
	if _, err := dec.Token(); err != nil {
		t.Fatal(err)
	}
	var syntaxTruncErr error
	for dec.More() {
		var v struct{ Name string }
		if err := dec.Decode(&v); err != nil {
			syntaxTruncErr = err
			break
		}
	}
	if syntaxTruncErr == nil {
		_, syntaxTruncErr = dec.Token()
	}

	decBad := json.NewDecoder(strings.NewReader(`[{"Name": INVALID}]`))
	_, _ = decBad.Token()
	var item struct{ Name string }
	syntaxBadErr := decBad.Decode(&item)

	decType := json.NewDecoder(strings.NewReader(`[{"Name": 123}]`))
	_, _ = decType.Token()
	typeBadErr := decType.Decode(&item)

	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"io.EOF", io.EOF, true},
		{"io.ErrUnexpectedEOF", io.ErrUnexpectedEOF, true},
		{"wrapped ErrUnexpectedEOF", fmt.Errorf("wrap: %w", io.ErrUnexpectedEOF), true},
		{"decoder truncated syntax/EOF error", syntaxTruncErr, true},
		{"bad syntax error", syntaxBadErr, false},
		{"type mismatch error", typeBadErr, false},
		{"generic error", errors.New("boom"), false},
		{"nil error", nil, false},
	} {
		if got := isTruncatedJSONError(tc.err); got != tc.want {
			t.Fatalf("isTruncatedJSONError(%s, %v) = %v, want %v", tc.name, tc.err, got, tc.want)
		}
	}

	if !exceededBrowseByteLimit(&io.LimitedReader{N: 0}, strings.NewReader("]"), io.EOF) {
		t.Fatal("expected exhausted stream with trailing closing bracket to count as exceeded limit")
	}
	if !exceededBrowseByteLimit(&io.LimitedReader{N: 0}, strings.NewReader("{"), syntaxTruncErr) {
		t.Fatal("expected exhausted stream with truncated JSON error and extra stdout bytes to count as exceeded limit")
	}
	if exceededBrowseByteLimit(&io.LimitedReader{N: 0}, strings.NewReader(""), io.EOF) {
		t.Fatal("exhausted stream with EOF on stdout must fail instead of truncating")
	}
	if exceededBrowseByteLimit(&io.LimitedReader{N: 1}, strings.NewReader("]"), io.EOF) {
		t.Fatal("non-exhausted stream must not count as exceeded limit")
	}
	if exceededBrowseByteLimit(&io.LimitedReader{N: 0}, strings.NewReader("]"), syntaxBadErr) {
		t.Fatal("syntax error must not be disguised as byte limit truncation")
	}
}

func TestBrowseRemoteByteLimitBoundaries(t *testing.T) {
	fakeBin := buildFakeRcloneBinary(t)
	cfg := filepath.Join(t.TempDir(), "rclone.conf")
	if err := os.WriteFile(cfg, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	app := &App{rclone: RcloneClient{Path: fakeBin, ConfigPath: cfg}}

	for _, tc := range []struct {
		name          string
		mode          string
		wantTruncated bool
	}{
		{"inside entry", "inside-entry", true},
		{"between entries after closing brace", "between-entries-after-brace", true},
		{"between entries after comma", "between-entries-after-comma", true},
		{"array closing bracket right past limit", "array-close-boundary", true},
		{"exact budget closed array", "exact-budget-closed", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload, expectedEntries := buildControlledLSJSON(t, 9000, tc.mode)
			fixture := filepath.Join(t.TempDir(), "lsjson.json")
			if err := os.WriteFile(fixture, payload, 0o600); err != nil {
				t.Fatal(err)
			}
			setFakeRcloneEnv(t, fixture, "", "", 0, 0)

			page1, err := app.Browse(context.Background(), BrowseRequest{Path: "synthetic:", Limit: 50})
			if err != nil {
				t.Fatalf("Browse(%s) unexpectedly failed: %v", tc.mode, err)
			}
			if page1.Truncated != tc.wantTruncated {
				t.Fatalf("Browse(%s) Truncated=%v, want %v (len=%d)", tc.mode, page1.Truncated, tc.wantTruncated, len(page1.Entries))
			}
			if len(page1.Entries) != 50 || page1.NextOffset != 50 || !page1.HasMore {
				t.Fatalf("unexpected page1 pagination: len=%d next=%d more=%v", len(page1.Entries), page1.NextOffset, page1.HasMore)
			}
			// Sort invariant: directory entry (idx 0) precedes file entries.
			if !page1.Entries[0].IsDir || page1.Entries[0].Name != "dir-00000.dat" || page1.Entries[1].Name != "file-00001.dat" {
				t.Fatalf("unexpected sort order: first=%+v second=%+v", page1.Entries[0], page1.Entries[1])
			}
			// Last valid entry is reachable via pagination.
			lastOffset := ((expectedEntries - 1) / 500) * 500
			lastPage, err := app.Browse(context.Background(), BrowseRequest{Path: "synthetic:", Offset: lastOffset, Limit: 500})
			if err != nil {
				t.Fatalf("Browse last page failed: %v", err)
			}
			gotCount := lastOffset + len(lastPage.Entries)
			if gotCount != expectedEntries {
				t.Fatalf("Browse(%s) returned total %d entries, want %d", tc.mode, gotCount, expectedEntries)
			}
		})
	}

	t.Run("scan limit preserves 10000 entries and marks truncated", func(t *testing.T) {
		var buf bytes.Buffer
		buf.WriteByte('[')
		for i := 0; i < browseScanLimit+1; i++ {
			if i > 0 {
				buf.WriteByte(',')
			}
			fmt.Fprintf(&buf, `{"Name":"item-%05d","IsDir":false,"Size":1}`, i)
		}
		buf.WriteByte(']')
		fixture := filepath.Join(t.TempDir(), "scan-over.json")
		if err := os.WriteFile(fixture, buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		setFakeRcloneEnv(t, fixture, "", "", 0, 0)
		res, err := app.Browse(context.Background(), BrowseRequest{Path: "synthetic:", Offset: browseScanLimit - 10, Limit: 50})
		if err != nil {
			t.Fatalf("Browse scan-over failed: %v", err)
		}
		if !res.Truncated || len(res.Entries) != 10 || res.HasMore || res.NextOffset != browseScanLimit {
			t.Fatalf("unexpected scan-over result: trunc=%v len=%d more=%v next=%d", res.Truncated, len(res.Entries), res.HasMore, res.NextOffset)
		}
	})

	t.Run("corrupt JSON before limit fails", func(t *testing.T) {
		fixture := filepath.Join(t.TempDir(), "bad.json")
		if err := os.WriteFile(fixture, []byte(`[{"Name":"ok.txt","IsDir":false,"Size":1}, {broken`), 0o600); err != nil {
			t.Fatal(err)
		}
		setFakeRcloneEnv(t, fixture, "", "", 0, 0)
		if _, err := app.Browse(context.Background(), BrowseRequest{Path: "synthetic:"}); err == nil {
			t.Fatal("corrupt small JSON unexpectedly succeeded")
		}
	})

	t.Run("corrupt JSON near 8 MiB limit fails instead of truncating", func(t *testing.T) {
		payload, _ := buildControlledLSJSON(t, 9000, "inside-entry")
		// Corrupt syntax right inside the 8 MiB prefix while keeping total length > 8 MiB.
		corrupt := make([]byte, len(payload))
		copy(corrupt, payload)
		idx := bytes.LastIndex(corrupt[:browseByteLimit-200], []byte(`"Name":`))
		if idx < 0 {
			t.Fatal("failed to locate Name field in payload")
		}
		copy(corrupt[idx:], []byte(`"Name": INVALID_SYNTAX_TOKEN_`))
		fixture := filepath.Join(t.TempDir(), "corrupt-8m.json")
		if err := os.WriteFile(fixture, corrupt, 0o600); err != nil {
			t.Fatal(err)
		}
		setFakeRcloneEnv(t, fixture, "", "", 0, 0)
		if _, err := app.Browse(context.Background(), BrowseRequest{Path: "synthetic:"}); err == nil {
			t.Fatal("corrupt JSON near 8 MiB boundary was misclassified as truncated")
		}
	})

	t.Run("type mismatch near 8 MiB limit fails instead of truncating", func(t *testing.T) {
		payload, _ := buildControlledLSJSON(t, 9000, "between-entries-after-brace")
		corrupt := make([]byte, len(payload))
		copy(corrupt, payload)
		// Corrupt the final complete entry right before byte browseByteLimit so
		// its JSON object finishes within the read budget and reaches Unmarshal.
		idx := bytes.LastIndex(corrupt[:browseByteLimit], []byte(`"Name":"file-`))
		if idx < 0 {
			t.Fatal("failed to locate Name string field in payload")
		}
		// Replace `"Name":"file-07350.dat"` (23 bytes) with `"Name":      1234567890` (23 bytes).
		copy(corrupt[idx:], []byte(`"Name":      1234567890`))
		fixture := filepath.Join(t.TempDir(), "type-8m.json")
		if err := os.WriteFile(fixture, corrupt, 0o600); err != nil {
			t.Fatal(err)
		}
		setFakeRcloneEnv(t, fixture, "", "", 0, 0)
		if _, err := app.Browse(context.Background(), BrowseRequest{Path: "synthetic:"}); err == nil {
			t.Fatal("type mismatch near 8 MiB boundary was misclassified as truncated")
		}
	})

	t.Run("incomplete stream stopping at exact 8 MiB with nonzero exit fails", func(t *testing.T) {
		payload, _ := buildControlledLSJSON(t, 9000, "between-entries-after-brace")
		// Truncate stdout at exactly browseByteLimit (no byte browseByteLimit+1) and fail exit code.
		fixture := filepath.Join(t.TempDir(), "crash-8m.json")
		if err := os.WriteFile(fixture, payload[:browseByteLimit], 0o600); err != nil {
			t.Fatal(err)
		}
		setFakeRcloneEnv(t, fixture, "1", "remote connection dropped at 8 MiB", 0, 0)
		if _, err := app.Browse(context.Background(), BrowseRequest{Path: "synthetic:"}); err == nil {
			t.Fatal("crashed incomplete stream at exact 8 MiB returned truncated success")
		}
	})

	t.Run("non-zero exit after valid small JSON fails", func(t *testing.T) {
		fixture := filepath.Join(t.TempDir(), "fail.json")
		if err := os.WriteFile(fixture, []byte(`[{"Name":"ok.txt","IsDir":false,"Size":1}]`), 0o600); err != nil {
			t.Fatal(err)
		}
		setFakeRcloneEnv(t, fixture, "1", "remote failure", 0, 0)
		if _, err := app.Browse(context.Background(), BrowseRequest{Path: "synthetic:"}); err == nil {
			t.Fatal("non-zero rclone exit succeeded")
		}
	})

	t.Run("caller deadline exceeded returns context error", func(t *testing.T) {
		fixture := filepath.Join(t.TempDir(), "slow.json")
		if err := os.WriteFile(fixture, []byte(`[{"Name":"ok.txt","IsDir":false,"Size":1}]`), 0o600); err != nil {
			t.Fatal(err)
		}
		setFakeRcloneEnv(t, fixture, "", "", 2000, 0)
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
		defer cancel()
		_, err := app.Browse(ctx, BrowseRequest{Path: "synthetic:"})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected caller deadline exceeded, got %v", err)
		}
	})

	t.Run("caller cancel while stalled at exact 8 MiB returns context.Canceled", func(t *testing.T) {
		payload, _ := buildControlledLSJSON(t, 9000, "between-entries-after-brace")
		fixture := filepath.Join(t.TempDir(), "stalled-8m.json")
		if err := os.WriteFile(fixture, payload[:browseByteLimit], 0o600); err != nil {
			t.Fatal(err)
		}
		setFakeRcloneEnv(t, fixture, "", "", 0, 2000)
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(120*time.Millisecond, cancel)
		_, err := app.Browse(ctx, BrowseRequest{Path: "synthetic:"})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected caller canceled, got %v", err)
		}
	})
}
